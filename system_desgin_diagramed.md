> Historical/target-design document. The runnable Fabric implementation is documented in [HYPERLEDGER.md](HYPERLEDGER.md), [HTTP contract v0.7](demo/HTTP-CONTRACT-v0.7.md) and [SECURITY.md](SECURITY.md). Anonymous-referral/ZK/emergency or deployment claims below do not override the implemented contract.

# CryptoCare: Friendly System Design

> Target architecture / design notes. The current local executable is defined by [HTTP contract v0.5](demo/HTTP-CONTRACT-v0.5.md) and [threat validation](SECURITY.md). The current executable uses identified student-specific Authority requests and protects counselling content. Anonymous-referral claims below describe the historical/alternative design. Fabric, institutional authentication, and independent key custody are not implemented by the demo.

> **Independent Project / IP2**  
> This is the proposed system design, not a live college service.

## 1. Project in one idea

CryptoCare is a counselling system that separates a student's identity from their counselling case.

The counsellor knows the student because counselling needs a trusted human relationship. If academic or welfare support is needed, an authorised office receives an **anonymous referral**: a random case ID and the minimum required information, but not the student's name, ID, contact details, or full notes.

```mermaid
flowchart LR
    S[Student] --> C[Counsellor]
    C -->|full confidential case| C
    C -->|anonymous referral: case ID + support need| A[Academic / welfare authority]
    A -. does not receive .-> I[Student identity or full notes]
```

## 2. A real-life example

A student is facing serious academic stress and cannot keep up with coursework. The counsellor asks the Academic Support Office about a short-term accommodation.

```text
Case ID: CASE-X91
Situation: A currently enrolled student is experiencing serious academic stress.
Request: Please provide the process for short-term academic support.
Identity: Not included.
```

The office can provide a process or decision using `CASE-X91`. The counsellor then explains the next step to the student. The office does not need to search for the student's identity.

## 3. People and what they can see

| Role | Main responsibility | Can see |
|---|---|---|
| Student | Receives counselling and accesses their own case. | Their own decrypted case. |
| Counsellor | Creates and manages an assigned case. | Student identity and full assigned case. |
| Authority | Arranges academic or welfare support. | Anonymous referral only. |
| IT/Auth admin | Runs college login. | Student login identity, not case content. |
| Case-system admin | Operates CryptoCare storage. | Ciphertext and random IDs, not plaintext. |
| Oversight admin | Operates the audit peer. | Audit data, not identity or plaintext. |

“Authority” can mean a Dean, Student Welfare Officer, Academic Support Office, or safeguarding committee. The real recipient must be agreed with the college.

## 4. Two IDs, not one

The system must never use a student ID as the counselling case ID.

```text
College login ID:  2023XXXX
Internal user ID:  user_7A
Counselling case:  case_X91
```

`user_7A` and `case_X91` are random values. They must not be calculated from the student ID, name, or email.

```mermaid
flowchart LR
    SID[Student ID<br/>known to college login] --> UID[Random user ID<br/>user_7A]
    UID --> CID[Random case ID<br/>case_X91]
    CID --> REF[Anonymous referral]
    SID -. never placed in .-> REF
```

## 5. Three-way separation of administration

No single administrator should hold both the real identity and readable counselling content.

```mermaid
flowchart TB
    AUTH[IT / Auth admin]
    CASE[Case-system admin]
    OVER[Oversight admin]

    AUTH --> AD[(Authentication DB<br/>student ID → user ID)]
    CASE --> CD[(Case DB<br/>user ID → case ID + ciphertext)]
    OVER --> FL[Fabric audit ledger]

    AUTH -. cannot directly see .-> CD
    CASE -. cannot decrypt .-> CD
    OVER -. cannot see .-> AD
    OVER -. cannot decrypt .-> CD
```

| Administrator | Holds or operates | Does not directly see |
|---|---|---|
| IT/Auth | Student ID, password hash, random user ID | Case ID and case content |
| Case-system | Random IDs and encrypted case data | Plaintext identity and notes |
| Oversight | Fabric audit peer/ledger | Identity and plaintext content |

This protects against one administrator acting alone. It does **not** protect against all administrators colluding; that must be stated honestly in the report.

## 6. Main architecture

```mermaid
flowchart LR
    S[Student device] -->|login| AS[College Auth Service]
    AS -->|signed token: user_7A| S
    S --> APP[CryptoCare service]
    CO[Counsellor device] --> APP
    AU[Authority device] --> APP

    AS --> ADB[(Authentication DB)]
    APP --> CDB[(Case DB<br/>ciphertext only)]
    APP --> FAB[Hyperledger Fabric<br/>3 organisation audit network]
```

Encryption and decryption happen on the student's or counsellor's device. The CryptoCare service should store and transport encrypted bytes; it should not receive private keys or readable case keys.

## 7. Login and case creation

```mermaid
sequenceDiagram
    participant S as Student device
    participant A as College Auth Service
    participant C as CryptoCare
    participant K as Counsellor device

    S->>A: Login with college credentials
    A->>A: Verify password hash
    A-->>S: Signed, expiring token with user_7A and role
    S->>C: Present token
    C->>C: Verify signature and expiry
    K->>C: Create random case_X91
    C-->>S: Return only this user's encrypted case data
```

The token contains the random user ID and role, not the real student ID. It should expire quickly. Passwords are for login only; they are not encryption keys.

## 8. How the case is encrypted

Each case has a randomly generated **case key**. The case key encrypts the note; copies of the case key are then locked separately for authorised readers.

```mermaid
flowchart TB
    N[Counselling note] -->|AES-256-GCM with random case key K| ENC[Encrypted note]
    K[Random case key K] -->|encrypt for student public key| KS[Key copy for student]
    K -->|encrypt for counsellor public key| KC[Key copy for counsellor]
    ENC --> DB[(Case database)]
    KS --> DB
    KC --> DB
```

The database stores:

```text
case_X91
encrypted note
case key copy encrypted for the student
case key copy encrypted for the counsellor
```

It does **not** store the plaintext note, the raw case key, or anyone's private key.

### Opening a case

```mermaid
flowchart LR
    DB[(Encrypted case DB)] --> EK[Encrypted key copy]
    EK -->|student or counsellor private key| K[Recovered case key]
    DB --> EN[Encrypted note]
    K -->|decrypt| NOTE[Readable note]
    EN --> NOTE
```

Only the student or assigned counsellor should be able to perform this decryption.

## 9. Encrypted identity mapping

The relationship between a real person and a case is also sensitive.

```text
Student identity mapping
{
  student_id: "2023XXXX",
  name: "Student A",
  case_id: "case_X91"
}
```

This object is encrypted with a separate random mapping key. Copies of that mapping key are locked for the student and assigned counsellor. Therefore, a case-system administrator can store the encrypted mapping but cannot read it.

## 10. Anonymous referral

The counsellor creates a **different**, smaller record for the Authority.

```mermaid
flowchart LR
    FULL[Full case + identity mapping] -->|remove identity and detailed notes| MIN[Minimum support information]
    MIN -->|encrypt with new referral key| REF[Encrypted referral]
    RK[Referral key] -->|lock for Authority public key| AK[Authority key copy]
    RK -->|lock for Counsellor public key| CK[Counsellor key copy]
    REF --> DB[(Case DB)]
    AK --> DB
    CK --> DB
```

The Authority can decrypt the referral but receives neither the full case key nor the identity-mapping key.

```text
Authority can read:          anonymous referral
Authority cannot read:       student identity, full notes, identity mapping
```

## 11. Where data lives

This selected design keeps case content and referral text **off-chain** in encrypted storage. Fabric stores the proof and audit information, not the private content itself.

```mermaid
flowchart TB
    DB[(Off-chain Case DB)]
    F[Fabric transaction]
    B[Block ledger history]
    W[(World-state DB)]

    DB -->|SHA-256 hash of ciphertext| F
    F --> B
    F --> W
```

| Location | Stores |
|---|---|
| Off-chain Case DB | Encrypted notes, encrypted identity mapping, encrypted referral, encrypted key copies |
| Fabric blocks | Random case/event IDs, action, role, timestamp, version, ciphertext hash, signatures, validation result |
| Fabric world state | Latest public case/event metadata for fast queries |

```text
Blocks      = complete permanent history
World state = current database view derived from that history
```

No Fabric block should contain a student ID, random user ID, full note, referral text, private key, or raw case key.

### What one Fabric block contains

The ledger stores **proofs and audit events**, not counselling content. Each new block links to the earlier block through a cryptographic hash.

![Fabric block anatomy for CryptoCare](diagrams/fabric-block-anatomy.svg)

### What the off-chain case database contains

```mermaid
flowchart LR
    subgraph DB[Encrypted off-chain Case Database]
        CASE[Case record: case_X91]
        NOTE[Encrypted counselling note<br/>AES-256-GCM ciphertext]
        MAP[Encrypted identity mapping<br/>Student A ↔ case_X91]
        REF[Encrypted anonymous referral]
        SK[Case-key copy for student]
        CK[Case-key copy for counsellor]
        AK[Referral-key copy for Authority]
        CASE --> NOTE
        CASE --> MAP
        CASE --> REF
        NOTE --> SK
        NOTE --> CK
        REF --> AK
    end
```

```mermaid
flowchart LR
    DB[(Encrypted off-chain database)] -->|SHA-256 hash of each ciphertext| TX[Fabric transaction]
    TX --> BL[Fabric block]
    CHANGE[Someone alters encrypted note] -->|hash no longer matches| DETECT[Fabric integrity check detects mismatch]
```

### What about Fabric Private Data Collections?

Fabric supports Private Data Collections (PDCs), where only selected peers receive private data. They are useful in some Fabric designs. **This document's selected design does not use PDCs for counselling notes, identity mappings, or referral text**; it keeps them encrypted off-chain and records only their hashes on Fabric. This avoids storing sensitive payloads on any shared Fabric peer.

## 12. When each role can see a case

The Authority does **not** see every case. The trigger is a counsellor creating a valid, minimum-information referral under the college's approved policy. Whether consent is required for a particular referral, or whether another legal basis applies, must be defined by the college.

```mermaid
flowchart TB
    START[Counsellor is handling case_X91] --> NEED{Needs academic or welfare support?}
    NEED -->|No| PRIVATE[Normal counselling<br/>Student + counsellor only]
    NEED -->|Yes| POLICY{Referral allowed by college policy?}
    POLICY -->|No| PRIVATE
    POLICY -->|Yes| MIN[Remove identity and full notes<br/>create minimum-information referral]
    MIN --> AUTH[Authority can decrypt referral only]
    AUTH --> EMERGENCY{Formal serious emergency?}
    EMERGENCY -->|No| END[Authority returns support process<br/>counsellor contacts student]
    EMERGENCY -->|Yes| REVIEW[Counselling + independent oversight review]
    REVIEW --> MVP[MVP: audit request only<br/>no automatic identity disclosure]
```

| Event or situation | Student / counsellor | Authority / Dean | IT/Auth admin | Case-system admin | Oversight admin |
|---|---|---|---|---|---|
| Normal counselling case | Full assigned case | No access | Login identity only | Ciphertext only | Audit metadata only |
| Case created or note updated | Full assigned case | No access | No case content | Ciphertext + random IDs | Event ID, case ID, hash, timestamp |
| Academic/welfare referral created | Full assigned case | **Anonymous referral only** | No case content | Encrypted referral only | Referral event/hash only |
| Authority responds to referral | Counsellor gives outcome to student | Their own response + referral | No case content | Ciphertext only | Event/hash only |
| Emergency access requested | Counsellor sees request | No automatic identity access | No case content | Ciphertext only | Reviews/endorses audit request |
| Identity disclosure | Outside the MVP | Not automatic; requires a separately defined college process | Depends on formal policy | Never plaintext by default | Independent approval/audit role |

### Four simple rules

1. **No referral means no Authority access.** A normal counselling case remains between the student and assigned counsellor.
2. **A referral reveals the need, not the person.** The Authority receives an encrypted anonymous referral for a random case ID.
3. **Technical administrators do not become counsellors.** They can operate their systems but should see login data or ciphertext, not readable case content.
4. **Emergency is not a shortcut.** The MVP logs and independently reviews such a request; it does not automatically reveal an identity to the Dean.

## 13. Fabric’s role

Fabric acts as the shared audit and integrity layer.

```mermaid
flowchart LR
    P[Client proposes action] --> E[Selected peers execute and endorse]
    E --> O[Orderer sequences transaction]
    O --> V[All peers validate signatures and rules]
    V -->|valid| L[Commit audit event]
    V -->|invalid| X[Record as invalid; no state change]
```

Fabric records actions such as:

```text
CASE_CREATED
CASE_UPDATED
CASE_REFERRED
EMERGENCY_ACCESS_REQUESTED
```

Important events require endorsements from more than one organisation. A simple policy is `OutOf(2, AuthMSP, CounsellingMSP, OversightMSP)`: any two of the three organisations must sign before the event is accepted.

If somebody changes ciphertext in the case database, its hash no longer matches the hash recorded on Fabric. That makes tampering detectable.

## 14. Corrections, key loss, and emergencies

| Situation | Proposed handling |
|---|---|
| A note needs correction | Create version 2 and mark version 1 as superseded. Do not silently overwrite history. |
| Student loses private key | Verify them in person; lock the case key for their new public key. |
| Counsellor changes | An authorised reader creates a new case key and locks it for the new authorised set. |
| Both authorised keys are lost | The record is unrecoverable unless the college deliberately adds a recovery mechanism. |
| Emergency identity disclosure | Outside the basic MVP; require formal policy, two-person authorisation, and a Fabric audit event. |

## 15. Security claims and limits

### The design aims to ensure

- A copied case database does not reveal readable identities or counselling notes.
- The student and assigned counsellor can read the full case.
- The Authority can read only the anonymous referral.
- One administrator cannot silently rewrite the accepted audit history.
- Changing stored ciphertext is detectable.

### The design does not solve

- A compromised student or counsellor device.
- An authorised person copying plaintext they can already read.
- A referral writer accidentally adding identifying details.
- All organisations colluding.
- IP-address or login-timing correlation.

## 16. MVP build order

```mermaid
flowchart LR
    A[1. Login + random IDs] --> B[2. Encrypted case database]
    B --> C[3. User keys + case encryption]
    C --> D[4. Encrypted identity mapping]
    D --> E[5. Anonymous encrypted referral]
    E --> F[6. Fabric audit network]
    F --> G[7. Security and access tests]
```

The strongest demo is: create a case, create an anonymous referral, show that the Authority can read only the referral, then show Fabric detecting an altered encrypted record or rejecting an unapproved audit transaction.

## 17. Project statement

> CryptoCare is a privacy-preserving counselling referral system. It separates student identity from counselling cases, encrypts private records before storage, and gives authorities only the minimum information required to arrange support. Hyperledger Fabric provides a shared, tamper-evident audit trail for important actions.
