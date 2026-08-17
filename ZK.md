# Optional zero-knowledge extension — gnark / Groth16

This document describes an optional extension, not a requirement for the core
MVP. The core system can authenticate students through the college login system
and protect identity from higher authorities using private storage, encryption,
anonymous case IDs, and Fabric access policies.

Zero-knowledge becomes relevant only if the project wants to prove that a person
is an eligible student without revealing their student ID even to the verifier.
It does not replace password security, MFA, role-based access control, or account
takeover protection.

---

## 1 · What the proof asserts

> *"I know a secret `sk` whose leaf sits in the Merkle tree of enrolled students published on this ledger, that leaf's department is CS, and here is a nullifier that lets you detect if I submit this same proof twice — and none of that tells you which leaf is mine."*

The authority learns exactly three things: the root is one they trust, the department is CS, and the nullifier is fresh. Which of the 1,024 students it is remains uniformly uncertain.

```mermaid
flowchart LR
  subgraph W["witness — never leaves the laptop"]
    SK["sk"]
    PA["merkle path[10]"]
    AT["year, hostel"]
  end
  subgraph P["public — goes on the ledger"]
    RT["root"]
    NL["nullifier"]
    DP["dept"]
  end
  W --> C{{"ReferralCircuit"}}
  C --> PR["proof (~200 bytes)"]
  P --> C
  PR --> CC["chaincode verifies"]
  P --> CC
```

---

## 2 · Circuit

| | Signal | Type |
|---|---|---|
| public | `Root` | Merkle root, read from `registry-cc` |
| public | `Nullifier` | `MiMC(sk, caseId)` |
| public | `Dept` | the single disclosed attribute |
| private | `Sk` | student secret |
| private | `Path[10]`, `Idx[10]` | Merkle authentication path |
| private | `Year`, `Hostel` | inside the leaf, never revealed |
| private | `CaseId` | also public in the tx, but bound in-circuit |

Constraints:

```
nym       = MiMC(Sk)
leaf      = MiMC(nym, Dept, Year, Hostel)
MerkleVerify(leaf, Path, Idx) == Root
Nullifier == MiMC(Sk, CaseId)
```

Four constraints, and each one is doing a job:

1. `nym` binds the secret to a public commitment the Registrar recorded.
2. `leaf` binds attributes to that commitment, so a student cannot claim a department that isn't theirs.
3. Merkle verification proves enrollment without revealing which leaf.
4. The nullifier is deterministic in `(sk, caseId)` — same student, same case, same nullifier → replay detected. Different case → unlinkable.

**Note what constraint 2 buys you:** `Dept` is public, so the circuit is *proving* that the disclosed department matches the one the Registrar recorded. Selective disclosure and integrity of the disclosed value are the same constraint.

---

## 3 · gnark sketch

Verify signatures against the gnark version you install — the API has shifted across releases.

```go
type ReferralCircuit struct {
    Root      frontend.Variable `gnark:",public"`
    Nullifier frontend.Variable `gnark:",public"`
    Dept      frontend.Variable `gnark:",public"`
    CaseId    frontend.Variable `gnark:",public"`

    Sk     frontend.Variable
    Year   frontend.Variable
    Hostel frontend.Variable
    Path   [10]frontend.Variable
    Idx    [10]frontend.Variable   // 0 = sibling on the right
}

func (c *ReferralCircuit) Define(api frontend.API) error {
    h, _ := mimc.NewMiMC(api)

    h.Write(c.Sk)
    nym := h.Sum()

    h.Reset()
    h.Write(nym, c.Dept, c.Year, c.Hostel)
    node := h.Sum()

    for i := 0; i < 10; i++ {
        api.AssertIsBoolean(c.Idx[i])
        left  := api.Select(c.Idx[i], c.Path[i], node)
        right := api.Select(c.Idx[i], node, c.Path[i])
        h.Reset()
        h.Write(left, right)
        node = h.Sum()
    }
    api.AssertIsEqual(node, c.Root)

    h.Reset()
    h.Write(c.Sk, c.CaseId)
    api.AssertIsEqual(h.Sum(), c.Nullifier)

    return nil
}
```

`api.Select(b, x, y)` returns `x` when `b == 1`. That is how you branch inside a circuit — there are no `if` statements, because every constraint must exist unconditionally.

`AssertIsBoolean` on the index bits is not optional. Without it a malicious prover supplies `Idx[i] = 5` and `Select` produces nonsense that may still satisfy the root check. **Unconstrained witness values are the classic ZK vulnerability class** — worth a paragraph in the report.

---

## 4 · Setup, proving, verification

```
compile   → frontend.Compile(ecc.BN254.ScalarField(), r1cs.NewBuilder, &circuit)
setup     → groth16.Setup(ccs) → provingKey, verifyingKey
prove     → groth16.Prove(ccs, pk, witness)          [student laptop]
verify    → groth16.Verify(proof, vk, publicWitness) [inside chaincode]
```

| Artifact | Size | Lives where |
|---|---|---|
| proving key | MB range | ships with the student CLI |
| verifying key | KB | **on-chain**, `vk~referral` |
| proof | ~200 bytes | transaction argument |

Publishing the verifying key on-chain matters: every peer verifies against the same key, and changing it is itself a transaction requiring Counselling ∧ Ombudsman endorsement. Nobody swaps in a key that validates forged proofs without leaving a record.

Serialise with gnark's `WriteTo` / `ReadFrom`, then base64 into transaction arguments.

### The trusted setup problem

Groth16 needs a per-circuit setup, and whoever runs it could forge proofs if they keep the toxic waste.

For the MVP, run it once with a script and **say so plainly** — "setup was performed by the development team; a production deployment requires a multi-party ceremony." Reviewers accept a stated limitation. They do not accept a security claim that quietly depends on trusting you.

If you'd rather avoid the conversation entirely, gnark also implements **PLONK**, which has a universal setup. Costs a larger proof and slower verification. Decide in week 1 — switching later invalidates every benchmark.

---

## 5 · Getting the proof into Fabric

```mermaid
sequenceDiagram
    participant St as Student CLI
    participant Co as Counsellor CLI
    participant CC as case-cc (on peer)

    Co->>St: caseId + current root
    St->>St: load sk + merkle path from local keystore
    St->>St: groth16.Prove(...)
    St-->>Co: proof.b64 + public inputs
    Co->>CC: Refer(caseId, seq, authority, dept, proof, root, nullifier, contentHash)
    CC->>CC: read vk~referral from world state
    CC->>CC: assert submitted root == root~<epoch> on ledger
    CC->>CC: groth16.Verify(...)
    CC->>CC: assert null~<nullifier> does not exist
    CC->>CC: write nullifier + col_referral packet
```

**The check people forget:** chaincode must confirm the `root` in the public inputs matches the root actually stored on the ledger. Otherwise a prover supplies their own root, builds a tree containing whatever leaf they like, and produces a perfectly valid proof about a tree nobody trusts. The proof is only as meaningful as the root it's anchored to.

---

## 6 · Practical gotchas

**Chaincode binary size.** gnark and its dependencies are not small. The chaincode container will take longer to build and be heavier than a typical Fabric example. Fine, but expect it and don't think something is broken.

**Determinism.** Verification is deterministic, which is what Fabric requires. Proving is not — gnark parallelises it — but proving happens off-chain, so it doesn't matter.

**Field elements, not integers.** `Dept` inside the circuit is an element of BN254's scalar field, not a Go string. Fix a mapping (`CS=1, EE=2, …`) in a shared package used by both the circuit and the chaincode. A mismatch here produces "proof invalid" with no useful error, and it will cost you a day if you don't set it up cleanly at the start.

**Merkle tree consistency.** The Go tree builder, the circuit's in-loop hashing, and the leaf encoding must agree exactly — same field ordering, same MiMC parameters, same left/right convention. Write a test that builds a tree, proves membership of leaf 7, and verifies, *before* touching Fabric at all. That test is your Step 1 exit criterion.

---

## 7 · What to measure

Even in an MVP, three numbers make the report stronger.

| Metric | How | Expected |
|---|---|---|
| Proving time | `go test -bench`, depth 10 | well under a second |
| Verification time | benchmark `groth16.Verify` | low milliseconds |
| Endorsement latency delta | `Refer` with vs. without verification | shows ZK is not the bottleneck |

That third row is the interesting one — it turns "we used zero-knowledge proofs" into "zero-knowledge verification adds N ms to Fabric's endorsement path", which is a claim with a number attached.
