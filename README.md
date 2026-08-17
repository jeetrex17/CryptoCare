# CryptoCare — MVP

Privacy-preserving student counselling on **Hyperledger Fabric**. The MVP separates
student identity from counselling cases so counsellors can work with a known
student while higher authorities receive only an anonymous case. Fabric's private
data and endorsement policy layers provide restricted storage and tamper-evident
access logging.

- **[HYPERLEDGER.md](HYPERLEDGER.md)** — the platform: which Fabric features we use, which we reject, and why
- **[BLOCKCHAIN.md](BLOCKCHAIN.md)** — Fabric network, state model, chaincode API, endorsement design, transaction lifecycle
- **[DECISIONS.md](DECISIONS.md)** — design decisions and the reasoning behind them

---

## The idea in three sentences

The counsellor knows the student — that's how counselling works, and there is no
reason to break that relationship. The privacy problem is escalation: when a
counsellor forwards a case to the Dean, the Dean should receive the issue and
necessary referral information without receiving the student's identity. The
system therefore keeps the login identity and counselling content separate, uses
an anonymous case ID for referrals, and records sensitive access through an
independent oversight process.

## Identity and case IDs

The college login ID and the case ID are different values:

```text
login ID:    DAIICT123
internal ID: USER-8472
case ID:     CASE-8F91A2
```

The college authentication system verifies the login. The counselling service
uses an internal identifier and keeps the identity mapping in protected storage.
The Dean sees only the case ID and permitted counselling content. Student IDs
must not appear in authority-visible records, referral data, case IDs, public
ledger state, or application logs.

For the MVP, one student may have one active case. The data model should remain
extensible to multiple cases over time.

---

## What the MVP does

| # | Capability | Where the work happens |
|---|---|---|
| 1 | College authenticates the student and creates a pseudonymous case | College login + protected identity mapping |
| 2 | Counsellor opens a case and refers it upward | `case-cc` + `col_referral` PDC |
| 3 | Authority reads the case, never the identity | PDC membership — bytes never reach their peer |
| 4 | Exceptional emergency access is separately approved and audited | `audit-cc` endorsement policy `AND(Counselling, Ombudsman)` |

**The demo:** the Dean can read the referral but cannot query the identity data.
An exceptional access request requires independent approval and leaves an audit
record.

## What the MVP does not do

State these in the report rather than letting a reviewer find them.

- No k-anonymity check on disclosed attributes
- No normal identity lookup by higher authorities; emergency access is a separately governed exception
- No duty-of-care path when a student won't consent
- No advanced revocation or emergency threshold encryption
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
| Chaincode | Go | Fabric chaincode and service implementation |
| Cryptography | Encryption, hashes, signatures | Protect records and make access tamper-evident |
| Clients | Go CLIs | Three roles, no UI in the MVP |

> **No zero-knowledge proofs.** They were scoped out deliberately, not skipped —
> in this design the counsellor knows the student by intent, so a proof that hides
> the student from the counsellor protects nobody. Private collections, pseudonymous
> case IDs, and endorsement policies already hide identity from the Dean.
> Full reasoning in [DECISIONS.md](DECISIONS.md).

---

## Build order

Do these in order. Do not start 2 until 1 works.

| # | Step | Done when |
|---|---|---|
| 1 | College login + protected identity mapping | student can authenticate without putting their ID in case data |
| 2 | 3-org network and private collections | Authority peer cannot query counselling identity data |
| 3 | Anonymous case and referral flow | Authority sees the case, not the name |
| 4 | Access control and audit chaincode | students see their own cases; counsellors see assigned cases |
| 5 | Emergency approval path | exceptional access requires oversight and leaves an audit record |

Steps 1–5 is roughly 5–6 weeks for two people, depending on the required demo
depth and Fabric deployment environment.

---

## Layout

```
IP2/
├── README.md
├── HYPERLEDGER.md         platform features and rationale
├── BLOCKCHAIN.md          Fabric design
├── DECISIONS.md           design decisions and rationale
├── chaincode/
│   ├── case-cc/           cases and referrals
│   └── audit-cc/          access and approval records
├── network/               3-org Fabric config, collections_config.json
├── cli/                   student / counsellor / authority
└── scripts/               network setup and seed demo data
```

---

## Two things to settle before writing code

1. **Who could realistically be the independent oversight org at DAIICT?** If it is
   another office reporting to the same Dean, the guarantee is weaker than the
   design implies — worth stating honestly in the report.
2. **What actually gets escalated in real counselling, and to whom?** Ten minutes
   with the counselling cell beats a week of guessing at the referral taxonomy.
3. **What qualifies as an emergency exception?** The university must define the
   serious-harm/crime threshold and the authorized approvers before implementation.
