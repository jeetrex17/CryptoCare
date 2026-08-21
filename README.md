# CryptoCare

> A privacy-preserving counselling referral system for a college.

CryptoCare helps a counsellor arrange academic or welfare support for a student **without automatically revealing the student's identity** to the receiving office.

## The idea

Counselling needs trust, so the counsellor knows the student. Privacy becomes important when support must be requested from another college office.

Instead of sending the student's name and full case history, CryptoCare sends an **anonymous referral**:

```text
Case ID: CASE-X91
Situation: A student needs academic support.
Request: Please provide the relevant support process.
Identity: Not included.
```

The Authority can help with the request, while the counsellor remains the student's contact point.

```mermaid
flowchart LR
    S[Student] --> C[Counsellor]
    C -->|full confidential case| C
    C -->|anonymous referral<br/>case ID + support need| A[Authority / support office]
    A -. never receives .-> I[Student identity or full notes]
```

## What each role can see

| Role | Can see |
|---|---|
| Student | Their own protected case |
| Counsellor | Full assigned case and student identity |
| Authority / Dean | Anonymous referral only |
| IT/Auth admin | Login identity, not case content |
| Case-system admin | Encrypted data and random IDs, not plaintext |
| Oversight admin | Audit information, not case content |

No referral means no Authority access.

## Where the data lives

```mermaid
flowchart LR
    APP[CryptoCare application] -->|encrypted notes, encrypted identity mapping,<br/>encrypted referral| DB[(Off-chain case database)]
    APP -->|case ID, event, timestamp,<br/>ciphertext hash, signatures| F[Hyperledger Fabric]
```

| Location | Stores |
|---|---|
| Encrypted off-chain database | Counselling notes, identity mapping, anonymous referral, encrypted key copies |
| Hyperledger Fabric | Hashes, audit events, timestamps, organisation approvals, validation results |

Fabric blocks never store student IDs, names, counselling notes, referral text, passwords, private keys, or raw encryption keys.

## Why Hyperledger Fabric is used

Fabric is the shared audit layer, not the counselling database.

- It records that an action happened, such as `CASE_CREATED`, `CASE_UPDATED`, or `CASE_REFERRED`.
- It stores a hash of encrypted data, so changing that data later can be detected.
- It can require more than one organisation to approve sensitive audit events.
- Multiple organisations retain the accepted audit history, making it difficult for one office to rewrite its own logs silently.

```mermaid
flowchart LR
    P[Propose event] --> E[Peers check and endorse]
    E --> O[Orderer creates block]
    O --> V[Peers validate signatures and policy]
    V -->|Valid| C[Commit audit event]
    V -->|Invalid| X[No state change]
```

## Example: referral flow

1. A student discusses a support need with their counsellor.
2. The counsellor creates a referral without direct identifying details.
3. The encrypted referral is stored outside the blockchain.
4. Fabric records the referral event and a hash of the encrypted referral.
5. The Authority reads the anonymous referral and returns a support process or decision using the random case ID.
6. The counsellor explains the outcome to the student.

## Important limits

- This is confidential counselling, not anonymous counselling: the counsellor knows the student.
- An authorised person can copy information they are already allowed to read.
- Referrals must avoid accidental identifying details.
- Emergency identity disclosure is outside the basic MVP and must require a formal college policy and independent approval.
- The current repository contains design documentation; the working prototype is the next phase.

## Further reading

- [Friendly system design](system_desgin_diagramed.md) — detailed data flow, encryption, roles, and diagrams.
- [How Fabric is used in CryptoCare](HYPERLEDGER.md) — Fabric's audit and approval role.
- [Detailed system design](SYSTEM_DESIGN.md) — deeper technical encryption and key-management design.
