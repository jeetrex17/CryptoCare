# Hyperledger — what we use, and why

Reference for the platform itself: what Hyperledger is, which Fabric features
this project actually depends on, which we deliberately leave on the table, and
what each one buys us.

[BLOCKCHAIN.md](BLOCKCHAIN.md) is the *design* — our network, our chaincode, our
policies. This document is the *platform* — the Fabric capabilities that design
is built out of. Read this one first if you have not worked with Fabric before.

---

## 1 · Hyperledger is an umbrella, not a product

"Built on Hyperledger" means nothing on its own. Hyperledger (now hosted under
LF Decentralized Trust) is a family of independent projects:

| Project | What it is | Relevant to us? |
|---|---|---|
| **Fabric** | Permissioned, modular DLT with private data and pluggable consensus | **Yes — this is our platform** |
| Besu | Ethereum client, public or permissioned, EVM + gas | No |
| Indy / Aries / AnonCreds | Self-sovereign identity: DIDs, verifiable credentials, ZK predicates | **Deliberately not — see below** |
| Cacti | Interoperability between ledgers | No |
| Caliper | Benchmarking harness | Maybe, if we do performance numbers |
| Firefly | Application/orchestration layer over several chains | No |

### The question an examiner will ask: "why not Indy?"

Indy is *the* Hyperledger identity project. Aries and AnonCreds give you
verifiable credentials with zero-knowledge selective disclosure more or less out
of the box. For a project titled *privacy-preserving identity management*, not
using it needs an answer.

The answer is that **our problem is not credential issuance — it is access
accountability.** Indy solves "prove an attribute about yourself without
revealing your identity." That is a real capability, and it is precisely the one
this design does not need: the counsellor knows the student by intent, and the
college login already establishes enrollment.

But the core of this project is the other half: *when the counselling office
does hold a student's identity, make it impossible for them to reach it quietly.*
That is a question about who must co-sign a read, and whether the read leaves a
record nobody can erase. Indy has no answer for it, because Indy has no notion
of an organisation whose signature is required before another organisation's
transaction becomes valid. Fabric's endorsement policies are exactly that.

Worth stating plainly in the report: Indy-style credentials become necessary the
moment you add an *anonymous* intake channel, where nobody — counsellor
included — learns who filed the case. That is real future work, and it is the
condition under which anonymous-credential technology stops being decoration.
See [DECISIONS.md](DECISIONS.md).

---

## 2 · Why Fabric and not a public chain

| Requirement | Fabric | Permissioned EVM (Besu) |
|---|---|---|
| Data that never reaches unauthorised nodes | Private data collections | Encrypt on-chain; everyone still holds the ciphertext |
| Multi-party consent enforced at validation | Endorsement policies | App-level multisig, bypassable if you control the app |
| Institutional identity | X.509 MSPs on existing PKI | Bare key pairs, no org semantics |
| Erasure of sensitive payloads | `PurgePrivateData` | Impossible |
| Cost model | None | Gas |

The decisive row is the second. Fabric lets us declare *"this write is invalid
unless the oversight org signed it"* and have every peer enforce that
independently of our application code.

The fourth row matters more than it looks for counselling records — an
append-only ledger and a right-to-erasure obligation are in direct tension, and
Fabric's private data has a purge path where an on-chain payload does not.

---

## 3 · Execute–order–validate

Most chains order first, then every node executes every transaction. Fabric
inverts it, and this ordering is the reason several of our properties are
possible at all.

```mermaid
flowchart LR
  A["1 · EXECUTE<br/>client sends proposal<br/>to endorsing peers"] --> B["2 · ORDER<br/>orderer sequences txs<br/>into blocks"]
  B --> C["3 · VALIDATE<br/>every peer checks policy<br/>+ MVCC, then commits"]
```

What each phase gives us:

- **Execute** — chaincode runs on *selected* peers only. Private data reaches
  only the orgs entitled to it, because only their peers run the code that
  touches it.
- **Order** — the ordering service sequences transactions **without executing
  them and without seeing private payloads.** It handles hashes and signatures.
  An orderer operator learns transaction volume and timing, nothing else.
- **Validate** — endorsement policy and MVCC checks happen here, on every peer,
  independently of the client. This is the enforcement point our whole
  audit-gate argument rests on.

**Consequence to remember:** a transaction that fails validation is still
written into the block, marked invalid. Failed attempts are not silently
discarded — they are permanently visible. For an audit-focused project that is a
feature, not a quirk.

---

## 4 · Feature inventory

Everything Fabric offers that is relevant, and our position on each.

| Feature | Using? | How, in this project |
|---|---|---|
| Channels | Yes, one | Single `counselling` channel; a channel is a separate ledger |
| MSP (X.509 identity) | Yes | Three org MSPs; every actor's org is cryptographically established |
| Fabric CA | Yes | One CA per org, issuing certs with role attributes |
| Attribute-based access control | Yes | `cid.GetAttributeValue` for roles inside an org |
| Chaincode (Go) | Yes | Three chaincodes, split along policy lines |
| Chaincode-level endorsement policy | **Yes — load-bearing** | The audit gate is one policy expression |
| Cross-chaincode invocation | **Yes — load-bearing** | How the audit gate becomes unavoidable |
| Private data collections | **Yes — load-bearing** | Identity and referral payloads never leave entitled peers |
| Transient data field | Yes | Private payloads bypass the transaction body entirely |
| `PurgePrivateData` | Planned | The erasure story for counselling records |
| MVCC concurrency control | Yes, implicitly | Prevents double-spend of one-shot records for free |
| Raft (etcdraft) ordering | Yes | Single node for the MVP |
| LevelDB state database | Yes | Key/range queries only — that is all our schema needs |
| Key-level endorsement | **No — it does not work here** | See §6; the reason is worth a report paragraph |
| Idemix | No | See §8 |
| CouchDB rich queries | No | See §8 |
| Multiple channels | No | Three orgs, one shared workflow |
| BFT ordering (Fabric 3.x) | No | Out of scope; note it as future work |
| Chaincode-as-a-service | No | Our chaincode images are small; revisit only if that changes |

---

## 5 · The features we lean on

### Private data collections

A collection is a named policy saying *which organisations' peers may hold this
data at all.* The private payload is disseminated peer-to-peer over gossip
between entitled orgs. Only a **hash** of it goes into the block.

That combination is the useful part: the hash makes the payload tamper-evident
and provable after the fact, while the payload itself was never published. We
get integrity and confidentiality from the same primitive.

Configuration knobs that matter to us:

| Field | Why we care |
|---|---|
| `policy` | Which orgs receive the data. The Authority org is simply not in `col_identity` |
| `memberOnlyRead` | Peer refuses read requests from clients outside the collection |
| `memberOnlyWrite` | Set false on the referral collection so a counsellor can write what an authority reads |
| `blockToLive` | Auto-expiry in blocks; `0` = keep forever. Relevant to a retention policy |
| `endorsementPolicy` | A collection can carry its own endorsement policy, separate from the chaincode's |

**The transient field is the detail people miss.** Private data is passed to
chaincode through a *transient* map, not as a normal argument. Transient data
never enters the transaction payload, so it is never sent to the ordering
service and never lands in a block. Getting this wrong — passing sensitive data
as a regular chaincode argument — puts the plaintext straight into the ledger,
permanently. It is the single easiest way to destroy this project's core claim,
so it belongs in code review checklists.

### Endorsement policies

A policy is a boolean expression over org signatures, evaluated by every peer at
validation:

```
AND('CounsellingMSP.member', 'OmbudsmanMSP.member')
OR('CounsellingMSP.member', 'AuthorityMSP.member')
```

This is not access control in the usual sense. It is **programmable multi-party
consent, enforced below the application.** A compromised counselling application
cannot skip it, because the check does not run in the application — it runs on
every peer, after ordering, against the signatures actually attached.

### Identity: MSP, CA, and attributes

An MSP answers "which organisation is this certificate from." That is the unit
Fabric policies speak in, and it maps cleanly onto our real-world orgs.

But MSP alone is too coarse — every counsellor and every counselling
administrator shares `CounsellingMSP`. For role checks inside an org we read
attributes the org's CA baked into the certificate:

```go
mspID, _ := cid.GetMSPID(stub)                    // which organisation
role, _, _ := cid.GetAttributeValue(stub, "role") // which role within it
```

Rule of thumb: **org-level decisions belong in endorsement policy; role-level
decisions belong in chaincode.** Policy is enforced by the network and cannot be
bypassed. Chaincode checks are enforced by code we wrote, and are only as good
as that code.

### MVCC, for free

Fabric records the version of every key a transaction read. At validation, if a
version has changed since endorsement, the transaction is marked
`MVCC_READ_CONFLICT`.

We get one-shot semantics from this without writing any locking logic: two
concurrent transactions consuming the same one-time record both endorse, both
get ordered, the first commits, the second is invalidated. Understanding that
this is what protects us — rather than reimplementing it badly in chaincode — is
the point.

---

## 6 · The Fabric limitation that shaped our design

The natural way to require an oversight signature on audit records is
**key-level endorsement**: `SetStateValidationParameter(key, policy)` attaches a
policy to an individual key.

**It cannot protect the creation of a key.** Key-level policies are evaluated
against the policy that existed *before* the transaction. A key that has never
existed has no policy attached, so validation falls back to the chaincode-level
policy — which the counselling org satisfies alone. You cannot protect a key's
creation with a policy set in the same transaction that creates it.

What works instead: **a write into a chaincode's namespace is validated against
that chaincode's endorsement policy, regardless of which chaincode issued the
write.** So audit records live in their own chaincode with a strict policy, and
the case chaincode writes into it via `InvokeChaincode`. Because Fabric
validates a transaction atomically, failing the audit write fails everything
else in that transaction too.

This is the single most defensible piece of engineering in the project. It is a
real platform constraint, discovered rather than assumed, with a design that
works around it. See [BLOCKCHAIN.md §3](BLOCKCHAIN.md) for the concrete split.

---

## 7 · Version and deployment choices

| Choice | Value | Reasoning |
|---|---|---|
| Fabric | **2.5 LTS** | Long-term support; `PurgePrivateData` available; stable docs and tutorials |
| Consensus | Raft (etcdraft), 1 node | Crash-fault-tolerant, not Byzantine. Fine for an MVP; **say so** |
| State DB | LevelDB | Our schema is composite keys and range queries; CouchDB buys nothing here |
| Chaincode lang | Go | Best-supported Fabric chaincode language; same language as our CLIs |
| Chaincode lifecycle | v2 `_lifecycle` | Per-org approve then commit — decentralised by default |

Note in the report that Fabric 3.x adds a BFT ordering service. We are not using
it, and the honest framing is: our threat model assumes orderers may crash, not
that they actively collude.

The v2 chaincode lifecycle is worth a sentence too — installing a chaincode
requires each org to *approve* a definition before it is committed. Upgrading the
chaincode that enforces our audit gate is itself a multi-org decision, not
something the counselling office can do unilaterally.

---

## 8 · Deliberately not used

Saying why you rejected something is stronger than not mentioning it.

**Idemix.** Fabric's built-in anonymous credential scheme lets a client sign
transactions without revealing which member of an org they are. Tempting for a
privacy project. We do not use it because our anonymity requirement points the
other way: we need the *counsellor* to be strongly identified and accountable,
while the *student* holds no Fabric identity at all. Idemix also constrains what
attributes can be disclosed, which does not fit an extensible attribute model.
Idemix would also add a second identity system to operate for no gain the
current scope can point to.

**CouchDB rich queries.** JSON queries are convenient but carry a real trap:
rich query results are **not** re-validated at commit time, so they are not
protected against phantom reads. Basing a write on a rich query invites subtle
consistency bugs. Our access patterns are key lookups and prefix ranges, which
LevelDB serves.

**Multiple channels.** A channel per org pair would fragment a workflow that all
three orgs participate in, and private data collections already provide the
confidentiality separation we need — within one shared ledger and one audit
trail.

**On-chain encryption of counselling notes.** Encrypting and storing on the
public ledger would mean every org holds the ciphertext forever, with the
security resting entirely on key management and on today's cryptography staying
unbroken. Private data collections mean the bytes are never delivered at all.

---

## 9 · What Fabric does *not* solve

Keep this section in the report. It protects the claims that are real.

- **Storing counselling notes in a private data collection is a replicated
  database with extra steps.** Fabric earns its place on the access-control
  side — multi-party consent, infrastructure-level segregation, an append-only
  log the counselling office cannot rewrite — not on the storage side.
- **A peer administrator can read their own org's private data off disk.**
  Collections defend against *other organisations*, not against an org's own
  infrastructure staff. Disk encryption and operational controls are separate
  problems.
- **Endorsement policies constrain writes, not what a client already saw.** A
  peer's endorsement response reaches the client before ordering. Policy stops
  the transaction from committing; it does not un-send the response.
- **Governance is not technical.** If the oversight org reports to the same
  official as the counselling office, the cryptography is sound and the
  guarantee is still weak. That is a question about DAIICT's org chart, and it
  is worth answering honestly rather than hiding behind the architecture.

---

## 10 · Reading list

| Topic | Where |
|---|---|
| Architecture and key concepts | `hyperledger-fabric.readthedocs.io` → *Key Concepts* |
| Private data | *Using Private Data in Fabric* tutorial |
| Endorsement policies | *Endorsement policies* + *Private data* → collection-level policy |
| Chaincode lifecycle | *Fabric chaincode lifecycle* |
| Working reference network | `fabric-samples/test-network` — start here before writing our own |

Start from `test-network` and modify it. Building a three-org network from
scratch as the first task is the most common way projects like this lose two
weeks.
