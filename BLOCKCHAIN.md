> Historical/target-design document. The runnable Fabric implementation is documented in [HYPERLEDGER.md](HYPERLEDGER.md), [HTTP contract v0.7](demo/HTTP-CONTRACT-v0.7.md) and [SECURITY.md](SECURITY.md). Anonymous-referral/ZK/emergency or deployment claims below do not override the implemented contract.

# CryptoCare — Blockchain Design

> Target architecture / design notes. The current local executable is defined by [HTTP contract v0.5](demo/HTTP-CONTRACT-v0.5.md) and [threat validation](SECURITY.md). The current executable uses identified student-specific Authority requests and protects counselling content. Anonymous-referral claims below describe the historical/alternative design. Fabric, institutional authentication, and independent key custody are not implemented by the demo.

Everything about the ledger: network, identity, state model, chaincode split,
endorsement policies, privacy boundaries, and access auditing.

The blockchain is a private college network. It is not a replacement for college
authentication: students log in through the college application, and the
application communicates with Fabric on their behalf.

> **Status: target design, not the shipped demo.** The runnable demo in
> `demo/` does not run Fabric, chaincode, endorsement policies or private
> data collections. It uses separate account-bound synthetic logins with
> per-account password-encrypted key fixtures instead of a shared browser
> keyring, and it records audit events in a persisted local hash chain
> (`adapter = local-hash-chain`). The loopback-only `/verify` page shows the
> redacted chain as linked blocks (sequence, event type, append timestamp,
> previous and current hash) with per-block server-reported local checks and
> a static summary of which roles can decrypt which records. A local
> administrator can rewrite both records and audit history; there are no real
> endorsements, org signatures or external anchors. See `demo/DEMO.md` and
> `demo/HTTP-CONTRACT-v0.2.md` for the implemented contract. Everything below
> remains the target design for a real deployment.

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

**The Ombudsman peer stores no counselling data.** It exists to approve or refuse
exceptional emergency-access transactions. That is a legitimate and slightly
unusual Fabric role — an org whose entire function is to be a required endorser —
and it is worth calling out in the report.

For the MVP a single Raft orderer node is fine. Note in the report that production wants three across different orgs, and that Raft is crash-fault-tolerant, not Byzantine (Fabric 3.x adds a BFT orderer if that matters to your threat model).

### The student has no Fabric identity

Students are **not** required to be enrolled in any Fabric MSP. They authenticate
through the college login system. The application maps the authenticated login to
an internal user ID and uses a random case ID for counselling records.

For example:

```text
login ID:    DAIICT123
internal ID: USER-8472
case ID:     CASE-8F91A2
```

The identity mapping is kept in protected counselling storage. The case ID is the
only identifier sent to higher authorities. Student IDs must not be written into
authority-visible state, referral records, case IDs, or logs.

This is a simplification, but it is also a privacy property worth claiming: the
student's login identity is not used as an on-chain identifier. The authentication
system knows the login, while the counselling system and higher authorities use
the internal user ID and random case ID.

---

## 3 · Chaincode split

This is the most important design decision in the project.

| Chaincode | Namespace holds | Endorsement policy |
|---|---|---|
| `case-cc` | Cases, referrals, and private-data hashes | `OR('CounsellingMSP.member','AuthorityMSP.member')` |
| `audit-cc` | **Access receipts only** | `AND('CounsellingMSP.member','OmbudsmanMSP.member')` |

### Why audit records need their own chaincode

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

    Cl->>CP: proposal RequestEmergencyAccess(caseId, reason)
    Cl->>OP: same proposal
    Note over CP,OP: both execute case-cc, which invokes audit-cc.WriteReceipt
    CP-->>Cl: endorsement (rwset incl. write to audit-cc namespace)
    OP-->>Cl: endorsement
    Cl->>O: tx with both signatures
    O->>O: validation — audit-cc policy needs Counselling ∧ Ombudsman ✓
    Note over O: without the Ombudsman signature this tx commits as INVALID
```

`case-cc` calls `audit-cc.WriteReceipt(...)` via `InvokeChaincode`. The resulting write lands in `audit-cc`'s namespace, so at validation time Fabric checks `audit-cc`'s policy. A requester who collects only their own org's endorsement produces a transaction that is ordered into a block and then **marked invalid** — the audit record is not written, and neither is anything else in that transaction, because Fabric validates a transaction atomically.

That last clause is the important one: **because the approval record and any protected emergency operation are in the same controlled workflow, failing the required endorsement prevents the operation from committing.** Normal referrals never perform an identity lookup.

### Emergency access, stated honestly

Normal operation has no identity lookup for the Dean or other higher authority.
If the university permits disclosure for imminent serious harm or a serious
crime, this must be a separate emergency procedure with a formally authorized
safeguarding officer and independent oversight. The request, decision, reason,
and result must be permanently audited.

The MVP does not attempt threshold encryption. The emergency exception and its
legal/institutional threshold must be defined by the university rather than
invented by the chaincode.

---

## 4 · World state key schema

All keys are composite keys via `stub.CreateCompositeKey(objectType, attrs)`.

### `case-cc`

| Key | Value | Notes |
|---|---|---|
| `case~<caseId>` | `{status, counsellorMSP, createdDay}` | timestamp bucketed to the day |
| `ref~<caseId>~<seq>` | `{authorityMSP, contentHash}` | public referral metadata |

### `audit-cc`

| Key | Value |
|---|---|
| `receipt~<caseId>~<txId>` | `{requester, requesterMSP, action, reason, txTime}` |

Composite keys give you range queries for free: `GetStateByPartialCompositeKey("receipt", []string{caseId})` lists every sensitive access request and decision for a case.

**Student-identifying values are never placed in authority-visible world state.**
Case IDs are random, and the identity mapping remains in protected counselling
storage.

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

**Demo this in the viva:** query `col_identity` from the Authority peer and show the refusal. It takes ten seconds and is more convincing than any diagram.

---

## 6 · Chaincode API

| Function | Chaincode | Caller | Effect |
|---|---|---|---|
| `OpenCase(caseId, handleCommit)` | case | counsellor | `case~` + identity into `col_identity` |
| `AppendNote(caseId, noteHash)` | case | counsellor | note into `col_identity` collection |
| `Refer(caseId, seq, authority, contentHash)` | case | counsellor | writes a referral packet to `col_referral` |
| `ReadReferral(caseId, seq)` | case | authority | reads `col_referral` |
| `RequestEmergencyAccess(caseId, reason)` | case → audit | safeguarding officer | requests exceptional access |
| `ApproveEmergencyAccess(caseId, requestId)` | audit | Ombudsman | records independent approval |
| `ListReceipts(caseId)` | audit | authorized auditor | range query over access history |

Role checks inside chaincode use the client identity library — `cid.GetMSPID(stub)` for the org, and `cid.GetAttributeValue(stub, "role")` for the OU baked into the cert by the org's CA. MSP alone is not enough: every counsellor and every counselling admin share `CounsellingMSP`.

---

## 7 · Transaction lifecycle

Where access checks and audit writes happen, and what that means for Fabric.

```mermaid
sequenceDiagram
    participant Cl as Counsellor client
    participant P as Endorsing peers
    participant O as Orderer
    participant C as All committing peers

    Note over Cl: student authenticated by the college application
    Cl->>P: proposal Refer(caseId, authority, contentHash, ...)
    P->>P: check role, case assignment, and private-data access
    P->>P: stage writes → WRITE SET
    P-->>Cl: signed read-write set
    Cl->>O: transaction
    O->>C: block
    C->>C: endorsement policy check
    C->>C: MVCC — are read-set versions still current?
    C->>C: commit, or mark INVALID
```

### Three consequences worth writing up

**Authorization happens at endorsement, on every endorsing peer.** Every peer must
produce a deterministic read-write set, so role checks, state reads, and audit
writes must behave identically across endorsers.

**Chaincode must be deterministic.** Every endorsing peer must produce a
byte-identical read-write set: no `time.Now()`, no `rand`, and no map iteration
order in anything that reaches the write set. Use `stub.GetTxTimestamp()`, which
comes from the proposal and is identical across endorsers.

**Conflicting updates are handled by Fabric's MVCC validation.** For example, two
simultaneous edits to the same case read the same old version; one commits and the
other is marked invalid because its read version is stale. The invalid attempt is
still visible in the block history, which supports auditing.

You do not need double-spend logic. You need to *understand* that this is what is protecting you, and say so.

---

## 8 · Endorsement policy summary

```
case-cc       OR('CounsellingMSP.member', 'AuthorityMSP.member')
audit-cc      AND('CounsellingMSP.member', 'OmbudsmanMSP.member')
```

Read it as a trust statement:

- Ordinary case work is fast and does not involve the Ombudsman.
- **No emergency access is approved without the Ombudsman.**

Three lines of channel configuration carrying the entire security argument of the project. That is the answer to "what did you actually design?"

---

## 9 · What to demo

These demos describe the target Fabric build; the commands below do not exist
in the current runnable demo. For the shipped local demo, follow the
walkthrough in [`demo/DEMO.md`](demo/DEMO.md): account sign-in, consent,
referral, audit and the loopback `/verify` local-chain page.

| Demo | Command shape | What it proves |
|---|---|---|
| Referral without identity | `authority-cli read-referral <caseId>` | case content, no name or student ID |
| PDC segregation | query `col_identity` from Authority peer | refused |
| Access control | student, counsellor, and Dean access tests | each role sees only its permitted data |
| **The thesis** | submit a referral and query from the Authority peer | referral works while identity remains unavailable |

The last row is the project. Build everything else so that this one lands.
