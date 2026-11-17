# How Hyperledger Fabric Is Used in CryptoCare

> Target architecture / design notes. The current local executable is defined by [HTTP contract v0.5](demo/HTTP-CONTRACT-v0.5.md) and [threat validation](SECURITY.md). The current executable uses identified student-specific Authority requests and protects counselling content. Anonymous-referral claims below describe the historical/alternative design. Fabric, institutional authentication, and independent key custody are not implemented by the demo.

> **Short version:** Fabric is CryptoCare's shared audit and integrity layer. It does not store counselling notes, identity mappings, or referral text.

## 1. Where Fabric sits in CryptoCare

CryptoCare has two different jobs:

1. Keep sensitive counselling information private.
2. Keep important actions verifiable across more than one college organisation.

The encrypted case database handles the first job. Hyperledger Fabric handles the second.

```mermaid
flowchart LR
    S[Student / counsellor devices] --> APP[CryptoCare application]
    APP -->|encrypted notes, identity mapping,<br/>encrypted referral| DB[(Off-chain case database)]
    APP -->|event, case ID, ciphertext hash,<br/>timestamp, signatures| F[Hyperledger Fabric]
    F --> AUDIT[Shared audit history]
```

Fabric receives a proof that encrypted data exists and has not changed. It does not receive the readable counselling content.

## 2. What is Hyperledger Fabric here?

Hyperledger Fabric is a **private blockchain for known organisations**. It is not Bitcoin and it does not need cryptocurrency or mining.

In CryptoCare, Fabric gives three organisations a shared, tamper-evident record of actions such as creating a case, changing encrypted data, creating a referral, or requesting an exceptional action.

```mermaid
flowchart TB
    subgraph FN[CryptoCare Fabric network]
        AUTH[Auth organisation peer<br/>confirms institutional identity]
        COUN[Counselling organisation peer<br/>records case events]
        OVER[Oversight organisation peer<br/>independent audit role]
        ORD[Orderer<br/>puts valid transactions in order]
    end

    AUTH --- ORD
    COUN --- ORD
    OVER --- ORD
```

Each peer holds the same approved audit history. This makes it harder for one office to silently rewrite its own logs.

## 3. What goes into Fabric, and what stays out?

| Goes into Fabric | Never goes into Fabric |
|---|---|
| Random case ID, such as `case_X91` | Student name, student ID, email, phone number |
| Event name: `CASE_CREATED`, `CASE_REFERRED` | Counselling note or referral text |
| Timestamp, version, pseudonymous actor role | Password, private key, raw case key |
| SHA-256 hash of encrypted ciphertext | Encrypted identity mapping and encrypted referral |
| Organisation signatures and validation result | Any plaintext content |

The actual records live in an encrypted off-chain case database. If anyone modifies a stored ciphertext, its SHA-256 hash will no longer match the hash recorded on Fabric.

```mermaid
flowchart LR
    NOTE[Encrypted case record] --> DB[(Off-chain database)]
    DB -->|SHA-256 hash| TX[Fabric transaction]
    TX --> BLOCK[Fabric block]
    ATTACK[Modified ciphertext] --> CHECK{Hash matches Fabric?}
    BLOCK --> CHECK
    CHECK -->|No| ALERT[Tampering detected]
```

## 4. When does CryptoCare use Fabric?

Fabric is called when an action must be auditable or independently approved.

| Situation | What the app stores off-chain | What Fabric records |
|---|---|---|
| Counsellor opens a case | Encrypted first case version | `CASE_CREATED`, random case ID, ciphertext hash |
| Counsellor updates a note | New encrypted case version | `CASE_UPDATED`, new hash, version, timestamp |
| Counsellor creates a referral | Encrypted anonymous referral | `CASE_REFERRED`, referral hash, case ID |
| Authority responds | Encrypted response/decision, if stored | Response event and hash |
| Exceptional action requested | Encrypted request details, if stored | `EMERGENCY_ACCESS_REQUESTED`, approvals, audit result |

```mermaid
sequenceDiagram
    participant C as Counsellor device
    participant DB as Encrypted case DB
    participant F as Fabric peers
    participant A as Authority

    C->>DB: Store encrypted anonymous referral
    C->>F: Submit CASE_REFERRED + referral hash
    F-->>C: Commit valid audit event
    C->>A: Send referral key copy and encrypted referral
    A->>A: Decrypt anonymous referral only
```

The Authority receives the referral because the counsellor referred the case. It does not gain access to the full case or identity mapping.

## 5. How Fabric accepts an action

Fabric follows **execute → order → validate**.

```mermaid
flowchart LR
    P[1. Client proposes an action] --> E[2. Selected peers execute rule checks<br/>and sign the result]
    E --> O[3. Orderer places transaction<br/>in the next block]
    O --> V[4. Every peer validates<br/>signatures and policy]
    V -->|Valid| C[Commit audit event]
    V -->|Invalid| X[Keep invalid attempt in history<br/>but do not change state]
```

This matters because the application cannot simply pretend it received approval. Every peer checks the signatures and policy before accepting the event.

## 6. Independent approval

Some sensitive actions should not be accepted with one office's signature alone.

For the MVP, the system design proposes a two-of-three organisation rule for important audit events:

```text
OutOf(2, AuthMSP, CounsellingMSP, OversightMSP)
```

```mermaid
flowchart TB
    R[Request to record a sensitive action] --> A[Auth organisation endorsement]
    R --> C[Counselling organisation endorsement]
    R --> O[Oversight organisation endorsement]
    A --> V{At least 2 valid endorsements?}
    C --> V
    O --> V
    V -->|Yes| OK[Fabric commits the event]
    V -->|No| NO[Fabric marks it invalid]
```

This does not automatically reveal any data. It only decides whether the audit event is accepted.

For an emergency disclosure, the final college policy should be stricter and name the authorised people. The MVP records the request and approval trail; it does not implement automatic identity disclosure.

## 7. What Fabric does not do

| Fabric does | Fabric does not do |
|---|---|
| Records a shared audit history | Replace the encrypted case database |
| Detects changed ciphertext through hashes | Decrypt counselling notes |
| Checks organisation approvals | Decide college safeguarding policy |
| Makes accepted events hard for one peer to rewrite | Stop an authorised user from copying plaintext they can read |

Fabric strengthens the technical controls. It cannot replace a real counselling policy, a trustworthy oversight role, secure user devices, or good staff practice.

## 8. Important limits for the report

- The counsellor knows the student by design. This is confidential counselling, not anonymous counselling.
- A compromised student or counsellor device can expose plaintext.
- All administrators colluding can weaken the separation-of-duties model.
- Referral writers must avoid accidentally including identifying details.
- Login timing and IP-address information are outside the MVP threat model.

## 9. Implementation choices for the MVP

| Component | Choice |
|---|---|
| Platform | Hyperledger Fabric 2.5 LTS |
| Organisations | Auth, Counselling, Oversight |
| Ordering | One Raft orderer for the demo |
| Chaincode | Go |
| Case content | Encrypted off-chain database |
| Fabric purpose | Hashes, events, endorsements, audit trail |

Private Data Collections are a Fabric feature, but they are not part of this selected design for counselling notes or referrals. Keeping all sensitive records encrypted off-chain makes the trust boundary easier to explain and keeps private payloads away from shared peers.

## 10. One sentence for the report

> CryptoCare uses Hyperledger Fabric as a permissioned audit layer: it records hashes and approval events for encrypted counselling records, while sensitive case content and identity mappings remain encrypted off-chain.
