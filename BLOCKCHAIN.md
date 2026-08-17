# Blockchain design — Hyperledger Fabric

Everything about the ledger: network, identity, state model, chaincode split, endorsement policies, and where zero-knowledge verification sits in the transaction lifecycle.

---

## 1 · Why Fabric and not an EVM chain

| Requirement | Fabric | Permissioned EVM |
|---|---|---|
| Data that never reaches unauthorised nodes | Private Data Collections | encrypt on-chain, everyone still holds ciphertext |
| Multi-party consent enforced at validation | Endorsement policies | app-level multisig, bypassable if you own the app |
| Institutional identity | X.509 MSPs, existing PKI | key pairs, no org semantics |
| Erasure | `PurgePrivateData` | impossible |
| Cost model | none | gas |

The decisive one is the second row. Fabric lets you say *"this write is invalid unless the Ombudsman signed it"* and have every peer enforce it independently of your application code.

---

## 2 · Network

```mermaid
flowchart TB
  subgraph ch["channel: counselling"]
    direction LR
    CNS["CounsellingOrg<br/>CounsellingMSP<br/>peer0, peer1"]
    AUT["AuthorityOrg<br/>AuthorityMSP<br/>peer0"]
    OMB["OmbudsmanOrg<br/>OmbudsmanMSP<br/>peer0"]
  end
  ORD["OrdererOrg — Raft, 1 node (MVP)"]
  ch --- ORD
```

Three orgs, one channel, three chaincodes. Each org runs its own Fabric CA.

| Org | Peers | Runs | Holds |
|---|---|---|---|
| CounsellingOrg | 2 | counsellor clients | `col_identity`, `col_referral` |
| AuthorityOrg | 1 | Dean / committee client | `col_referral` |
| OmbudsmanOrg | 1 | endorsement only | nothing |

**The Ombudsman peer stores no private data.** It exists purely to sign or refuse identity-access transactions. That is a legitimate and slightly unusual Fabric role — an org whose entire function is to be a required endorser — and it is worth calling out in the report.

For the MVP a single Raft orderer node is fine. Note in the report that production wants three across different orgs, and that Raft is crash-fault-tolerant, not Byzantine (Fabric 3.x adds a BFT orderer if that matters to your threat model).

### The student has no Fabric identity

Students are **not** enrolled in any MSP. They run an offline prover that emits a proof blob, and the counsellor submits it.

This is a simplification, but it is also a privacy property worth claiming: there is no student certificate to correlate, no enrollment record in a CA database tying a person to their on-chain activity, and no client TLS session to timing-analyse. Identity enters the system exactly once, through the Registrar, and never again.

---

## 3 · Chaincode split — and why it's three, not one

This is the most important design decision in the project.

| Chaincode | Namespace holds | Endorsement policy |
|---|---|---|
| `registry-cc` | Merkle root, verifying key | `AND('CounsellingMSP.member','OmbudsmanMSP.member')` |
| `case-cc` | Cases, referrals, nullifiers | `OR('CounsellingMSP.member','AuthorityMSP.member')` |
| `audit-cc` | **Access receipts only** | `AND('CounsellingMSP.member','OmbudsmanMSP.member')` |

### Why receipts need their own chaincode

The obvious approach is key-level endorsement — `SetStateValidationParameter(key, policy)` — to demand an Ombudsman signature on `receipt~*` keys.

**It does not work**, and understanding why is worth a paragraph in your report.

Key-level endorsement policies are evaluated against the policy that existed **before** the transaction. For a receipt key that has never existed, there is no key-level policy yet, so validation falls back to the chaincode-level policy — which a counsellor alone satisfies. You cannot protect the *creation* of a key with a policy set in the same transaction that creates it.

**The mechanism that does work:** in Fabric, a write into a chaincode's namespace is validated against **that chaincode's** endorsement policy, regardless of which chaincode issued the write. So:

```mermaid
sequenceDiagram
    participant Cl as Counsellor client
    participant CP as Counselling peer
    participant OP as Ombudsman peer
    participant O as Orderer

    Cl->>CP: proposal ResolveIdentity(caseId, reason)
    Cl->>OP: same proposal
    Note over CP,OP: both execute case-cc, which invokes audit-cc.WriteReceipt
    CP-->>Cl: endorsement (rwset incl. write to audit-cc namespace)
    OP-->>Cl: endorsement
    Cl->>O: tx with both signatures
    O->>O: validation — audit-cc policy needs Counselling ∧ Ombudsman ✓
    Note over O: without the Ombudsman signature this tx commits as INVALID
```

`case-cc` calls `audit-cc.WriteReceipt(...)` via `InvokeChaincode`. The resulting write lands in `audit-cc`'s namespace, so at validation time Fabric checks `audit-cc`'s policy. A counsellor who collects only their own org's endorsement produces a transaction that is ordered into a block and then **marked invalid** — the receipt is not written, and neither is anything else in that transaction, because Fabric validates a transaction atomically.

That last clause is the important one: **because the receipt write and the identity read are in the same transaction, failing the receipt fails the whole thing.** The counsellor cannot get the identity without the receipt committing.

### The remaining hole, stated honestly

The counsellor's client still *receives* the identity in the endorsement response from their own peer, before ordering. A counsellor could collect that response and abandon the transaction.

The MVP does not close this. The full design closes it with threshold encryption — the Ombudsman releases a second decryption key share only on the commit event. **Write this limitation into the report explicitly** and describe the fix; a reviewer who finds it themselves will assume you didn't know.

---

## 4 · World state key schema

All keys are composite keys via `stub.CreateCompositeKey(objectType, attrs)`.

### `registry-cc`

| Key | Value | Written by |
|---|---|---|
| `root~<epoch>` | `{root, treeSize, publishedBy, txTime}` | Registrar admin |
| `vk~referral` | Groth16 verifying key bytes | admin, once |

### `case-cc`

| Key | Value | Notes |
|---|---|---|
| `case~<caseId>` | `{status, counsellorMSP, createdDay}` | timestamp bucketed to the day |
| `null~<nullifierHex>` | `{caseId, spentAtDay}` | **existence means spent** |
| `ref~<caseId>~<seq>` | `{authorityMSP, dept, nullifier, contentHash}` | public referral record |

### `audit-cc`

| Key | Value |
|---|---|
| `receipt~<caseId>~<txId>` | `{requester, requesterMSP, reason, txTime}` |

Composite keys give you range queries for free: `GetStateByPartialCompositeKey("receipt", []string{caseId})` lists every identity access on a case — which is the query a student runs to audit their own record.

**Nothing identifying is ever in a world state key or value.** Case IDs are random, nullifiers are hashes, and dept is coarse.

---

## 5 · Private data collections

`network/collections_config.json`:

```json
[
  {
    "name": "col_identity",
    "policy": "OR('CounsellingMSP.member')",
    "requiredPeerCount": 1,
    "maxPeerCount": 2,
    "blockToLive": 0,
    "memberOnlyRead": true,
    "memberOnlyWrite": true
  },
  {
    "name": "col_referral",
    "policy": "OR('CounsellingMSP.member','AuthorityMSP.member')",
    "requiredPeerCount": 1,
    "maxPeerCount": 3,
    "blockToLive": 0,
    "memberOnlyRead": true,
    "memberOnlyWrite": false
  }
]
```

| Field | Meaning here |
|---|---|
| `policy` | which orgs' peers receive the data at all |
| `memberOnlyRead` | peer refuses read requests from non-member clients |
| `memberOnlyWrite` | `false` on `col_referral` so a counsellor can write a packet an authority reads |
| `blockToLive: 0` | never auto-expire; MVP keeps everything |

Only the **hash** of private data goes on the public ledger. That hash is what makes the content tamper-evident without publishing it — the property that lets you claim integrity and confidentiality at once.

**Demo this in the viva:** query `col_identity` from the Authority peer and show the refusal. It takes ten seconds and it's more convincing than any diagram.

---

## 6 · Chaincode API

| Function | Chaincode | Caller | Effect |
|---|---|---|---|
| `PublishRoot(epoch, root, size)` | registry | admin | writes `root~<epoch>` |
| `PublishVK(vkBytes)` | registry | admin | writes `vk~referral` |
| `OpenCase(caseId, handleCommit)` | case | counsellor | `case~` + identity into `col_identity` |
| `AppendNote(caseId, noteHash)` | case | counsellor | note into `col_identity` collection |
| `Refer(caseId, seq, authority, dept, proof, pubInputs, contentHash)` | case | counsellor | **verifies proof**, spends nullifier, writes `col_referral` |
| `ReadReferral(caseId, seq)` | case | authority | reads `col_referral` |
| `ResolveIdentity(caseId, reason)` | case → audit | counsellor | writes receipt, then returns identity |
| `ListReceipts(caseId)` | audit | anyone | range query — the student's audit view |

Role checks inside chaincode use the client identity library — `cid.GetMSPID(stub)` for the org, and `cid.GetAttributeValue(stub, "role")` for the OU baked into the cert by the org's CA. MSP alone is not enough: every counsellor and every counselling admin share `CounsellingMSP`.

---

## 7 · Transaction lifecycle, with ZK in it

Where exactly the proof gets verified, and what that means for Fabric.

```mermaid
sequenceDiagram
    participant Cl as Counsellor client
    participant P as Endorsing peers
    participant O as Orderer
    participant C as All committing peers

    Note over Cl: student's proof already generated offline
    Cl->>P: proposal Refer(caseId, proof, pubInputs, ...)
    P->>P: read vk~referral, root~<epoch> → READ SET
    P->>P: groth16.Verify(proof, vk, publicWitness)
    P->>P: check null~<nullifier> absent → READ SET
    P->>P: stage writes → WRITE SET
    P-->>Cl: signed read-write set
    Cl->>O: transaction
    O->>C: block
    C->>C: endorsement policy check
    C->>C: MVCC — are read-set versions still current?
    C->>C: commit, or mark INVALID
```

### Three consequences worth writing up

**Verification happens at endorsement, on every endorsing peer.** Not once — N times, in parallel. That is where your latency measurement should focus. Groth16 verification is a fixed-size pairing check in the low milliseconds, so it is unlikely to be your bottleneck, but measure it rather than assert it.

**Chaincode must be deterministic.** Every endorsing peer must produce a byte-identical read-write set. Groth16 verification is deterministic, so this is fine — but it means: no `time.Now()`, no `rand`, no map iteration order in anything that reaches the write set. Use `stub.GetTxTimestamp()`, which comes from the proposal and is identical across endorsers.

**Nullifier double-spend is handled by Fabric, not by you.** Two concurrent `Refer` calls carrying the same nullifier both read "key absent", both endorse successfully, both get ordered. The first commits. The second fails validation with `MVCC_READ_CONFLICT`, because the version of `null~<nullifier>` it read no longer matches. The invalid transaction is still recorded in the block, marked invalid — so the attempt is visible forever, which is a bonus.

You do not need double-spend logic. You need to *understand* that this is what is protecting you, and say so.

---

## 8 · Endorsement policy summary

```
registry-cc   AND('CounsellingMSP.member', 'OmbudsmanMSP.member')
case-cc       OR('CounsellingMSP.member', 'AuthorityMSP.member')
audit-cc      AND('CounsellingMSP.member', 'OmbudsmanMSP.member')
```

Read it as a trust statement:

- Nobody sets the enrollment tree alone.
- Ordinary case work is fast and does not involve the Ombudsman.
- **Nobody resolves an identity without the Ombudsman.**

Three lines of channel configuration carrying the entire security argument of the project. That is the answer to "what did you actually design?"

---

## 9 · What to demo

| Demo | Command shape | What it proves |
|---|---|---|
| Referral without identity | `authority-cli read-referral <caseId>` | case content + `dept=CS`, no name |
| Proof is actually checked | submit a tampered proof | chaincode rejects at endorsement |
| PDC segregation | query `col_identity` from Authority peer | refused |
| Replay prevention | submit the same proof twice | second tx commits as INVALID |
| **The thesis** | `docker stop peer0.ombudsman` then `ResolveIdentity` | referrals still work, identity lookup does not |

The last row is the project. Build everything else so that this one lands.
