# Sealed Referral — MVP

Privacy-preserving student counselling on **Hyperledger Fabric**, using **zk-SNARKs** for anonymous referral and Fabric's **endorsement policy layer** for unforgeable access logging.

- **[BLOCKCHAIN.md](BLOCKCHAIN.md)** — Fabric network, state model, chaincode API, endorsement design, transaction lifecycle
- **[ZK.md](ZK.md)** — circuit design, gnark implementation, proof→chaincode integration
- **[diagrams/](diagrams/)** — five editable Excalidraw scenes; drag onto [excalidraw.com](https://excalidraw.com)

---

## The idea in three sentences

The counsellor knows the student — that's how counselling works, and there's no reason to break it. The problem is escalation: today, when a counsellor forwards a case to the Dean, the Dean learns the student's identity along with their psychological issue. So the Dean instead receives the case plus a **zero-knowledge proof** that a genuinely enrolled CS student owns it, and if anyone wants to resolve that case back to a real person, the ledger **forces a permanent public receipt signed by an organisation outside the counselling office**.

---

## What the MVP does

| # | Capability | Where the work happens |
|---|---|---|
| 1 | Registrar publishes a Merkle tree of enrolled students | `registry-cc`, endorsed by Counselling ∧ Ombudsman |
| 2 | Student proves enrollment in zero-knowledge, discloses only `dept` | gnark Groth16, verified **inside chaincode** |
| 3 | Nullifier prevents proof replay | Fabric MVCC read-conflict — no extra logic |
| 4 | Counsellor opens a case and refers it upward | `case-cc` + `col_referral` PDC |
| 5 | Authority reads the case, never the identity | PDC membership — bytes never reach their peer |
| 6 | Identity lookup requires an Ombudsman-signed receipt | `audit-cc` endorsement policy `AND(Counselling, Ombudsman)` |

**The demo:** stop the Ombudsman peer. Referrals keep working. Identity lookup stops working. That single fact is the thesis of the whole project.

## What the MVP does not do

State these in the report rather than letting a reviewer find them.

- No k-anonymity check on disclosed attributes (a 3-person department is still identifiable from `dept + year`)
- No break-glass / threshold unmasking
- No duty-of-care path when a student won't consent
- No epochs or revocation — one static tree
- No web UI, CLI only
- No benchmarks

---

## Where Hyperledger genuinely earns its place

The question your examiner will ask. Three honest answers and one honest concession.

**1. Endorsement policy is programmable multi-party consent.**
The Ombudsman gate is not application code that a compromised server could skip. It is enforced by *every peer* during validation: a transaction writing into `audit-cc`'s namespace without an Ombudsman signature is marked invalid at commit and the write is discarded. No database has an equivalent.

**2. Private data collections segregate at the infrastructure level.**
It is not "the Authority is not permitted to query identity data". Those bytes are never gossiped to an Authority peer at all. Access control by *absence*, not by permission check.

**3. The audit log is append-only and multi-org replicated.**
No single organisation can rewrite the receipt history, including the counselling office that the log exists to constrain.

**The concession:** storing session notes in a private data collection is a replicated database with extra steps. Say so. Claiming otherwise damages the three claims above, which are real.

---

## Stack

| Layer | Choice | Why |
|---|---|---|
| Ledger | Fabric 2.5 LTS, 3 orgs, Raft | Permissioned, MSP identity, PDCs, endorsement policies |
| Chaincode | Go | Same language as gnark — no FFI, no bridge |
| Proof system | Groth16 / BN254 via **gnark** | Verification is fast and deterministic, which chaincode requires |
| Hash | MiMC | SNARK-friendly, native in gnark-crypto |
| Clients | Go CLIs | Three roles, no UI in the MVP |

> **Do not mix circom/snarkjs with Go chaincode.** The circom→gnark verifier bridge is the single most common way projects like this stall. All-Go end to end.

---

## Build order

Do these in order. Do not start 2 until 1 works.

| # | Step | Done when |
|---|---|---|
| 1 | gnark circuit + Go prover, standalone | proof verifies in a plain `go test` |
| 2 | Verify that proof inside Fabric chaincode | chaincode accepts a valid proof, rejects a tampered one |
| 3 | 3-org network, both PDCs configured | Authority peer queries `col_identity` → refused |
| 4 | Full referral flow end to end | Authority sees the case, cannot see the name |
| 5 | `audit-cc` + cross-chaincode receipt write | stop Ombudsman peer → identity lookup breaks |

**Step 1 is the risky one.** If it isn't working by the end of week 1, the problem is the ZK toolchain, not your Fabric config — and you want to know that in week 1, not week 6.

Steps 1–5 is roughly 5–6 weeks for two people.

---

## Layout

```
IP2/
├── README.md
├── BLOCKCHAIN.md          Fabric design
├── ZK.md                  circuit design
├── diagrams/              5 editable .excalidraw scenes + generate.py
├── circuit/               gnark circuit, setup, prover
├── chaincode/
│   ├── registry-cc/       Merkle root + verifying key
│   ├── case-cc/           cases, referrals, proof verification
│   └── audit-cc/          receipts — the Ombudsman-gated namespace
├── network/               3-org Fabric config, collections_config.json
├── cli/                   student / counsellor / authority
└── scripts/               build tree, publish root, seed demo data
```

---

## Two things to settle before writing code

1. **Who could realistically be the Ombudsman org at DAIICT?** If it's another office reporting to the same Dean, the guarantee is weaker than the design implies — worth knowing now, and worth stating honestly in the report either way.
2. **What actually gets escalated in real counselling, and to whom?** Ten minutes with the counselling cell beats a week of guessing at the referral taxonomy.
