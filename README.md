# CryptoCare

> A privacy-preserving counselling referral system for a college.

CryptoCare helps a counsellor arrange academic or welfare support for a student **without automatically revealing the student's identity** to the receiving office.

## Run the local demo

```sh
cd demo
python3 run.py --fresh
```

Open http://localhost:8080 and sign in with a synthetic account. Requires Python 3 and Go 1.26.6+. [Demo guide](demo/DEMO.md) includes the walkthrough, tests and limitations.

The v0.4 demo has three synthetic students, two counsellors, account-scoped case access, an assigned-student selector, and logout. One case per student; a counsellor can manage several assigned students. Start fresh once after updating from a v0.2 or older release. Published fixture credentials and server-provisioned password-encrypted keys are local-demo limits, not college authentication or zero knowledge. See [current contract](demo/HTTP-CONTRACT-v0.4.md).

The runnable demo uses browser AES-GCM/RSA-OAEP encryption, encrypted case content with server-side ownership metadata and a persisted local hash-chain audit. On the default loopback server, `/verify.html` shows the redacted audit chain as linked blocks with per-block server-reported local check status and a static summary of which roles can decrypt which records; these are local consistency checks, not independent verification. It does not run Hyperledger Fabric, independent endorsements or an external anchor. The Fabric sections below describe the target design, not the current executable. No zk-SNARKs are required or implemented. Use fictional data only.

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
2. Authority sends a request to a counsellor. The counsellor selects an assigned case, drafts a specific anonymous response, and explicitly asks the student for consent. The student reviews that draft and approves its exact encrypted release envelope.
3. The assigned counsellor decrypts and reviews that approved envelope, then releases it unchanged. The encrypted referral is stored outside the blockchain.
4. In the target architecture, Fabric records the referral event and a hash of the encrypted referral.
5. The Authority reads the anonymous referral. In the target workflow it returns a support process or decision using the random case ID; the current demo inbox is read-only.
6. The counsellor explains the outcome to the student.

## Important limits

- This is confidential counselling, not anonymous counselling: the counsellor knows the student.
- An authorised person can copy information they are already allowed to read.
- Referrals must avoid accidental identifying details.
- Emergency identity disclosure is outside the basic MVP and must require a formal college policy and independent approval.
- The runnable local implementation is in `demo/`. It uses separate account-bound synthetic logins with per-account password-encrypted key fixtures rather than sample role sessions or a shared browser keyring; it is still not production authentication or isolated user devices. The demo server provisions the fixture keys and knows their published passwords, so this is not zero knowledge.
- Local records survive normal restart; the JSON snapshot uses rename but does not fsync, so power-loss/crash durability is not promised.
- Current local audit checks detect inconsistent records/history, but an administrator controlling both can rewrite them.

## Further reading

- [Threat model and validation](SECURITY.md) — tested boundaries, evidence, and residual risks.
- [Friendly system design](system_desgin_diagramed.md) — detailed data flow, encryption, roles, and diagrams.
- [How Fabric is used in CryptoCare](HYPERLEDGER.md) — Fabric's audit and approval role.
- [Detailed system design](SYSTEM_DESIGN.md) — deeper technical encryption and key-management design.
