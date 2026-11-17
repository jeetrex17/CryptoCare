# CryptoCare

A local demonstration of **consent-controlled counselling information sharing** for a college.

Authority identifies a student and explains what information it needs. The application routes the request to that student’s assigned counsellor. The counsellor drafts a minimal response, the student reviews it, and only the exact approved response can be released.

**Authority already knows the requested student’s identity.** This workflow protects confidential counselling content; it does not claim to hide identity from the requesting office.

## Run

```sh
cd demo
python3 run.py
```

Open [CryptoCare](http://localhost:8080). Requires Python 3 and Go 1.26.6+. Use [synthetic accounts](demo/DEMO-CREDENTIALS.md) and fictional data only.

The default command keeps using `demo/data/synthetic-demo.json` and its matching key file. `--fresh` deliberately creates a separate empty temporary database on each run; it does not delete older cases. This v0.5 update does **not** require `--fresh` for v0.3/v0.4 data. Restart the server after updating. Use `python3 run.py --db /path/to/your/db.json` to resume a particular earlier database; the launcher prints its exact resume command. See the [demo guide](demo/DEMO.md).

The interface uses compact forms, bordered paper cards and nearby actions. Unsent text is protected when navigating within the workspace; Verify opens separately. The workspace has separate task pages for each role. Browser reload keeps the verified session, selected page and account decryption capability for up to one hour. Restart the server once after updating to load the session/status handlers; no data reset is needed. See [workspace controls](demo/DEMO.md#using-the-workspace).

## The workflow

```mermaid
flowchart LR
    A[Authority: student ID + purpose] --> C[Assigned counsellor]
    C --> D[Minimal case-specific draft]
    D --> S[Owning student reviews]
    S -->|consent| R[Counsellor releases exact approved response]
    R --> A
```

1. Authority selects an enrolled student and states the purpose and minimum information required. The server determines the assigned counsellor; the client cannot route it to someone else.
2. The counsellor’s inbox identifies the student and request. It opens that student’s existing case or preselects them when creating a case.
3. The counsellor writes a separate response for that student. A request for one student cannot be attached to another student’s case, including under the same counsellor.
4. The student sees who requested the information, why, and the exact draft. Creating a case or sending an Authority request never automatically asks for consent.
5. After approval, the counsellor reviews and releases the unchanged encrypted response. Revocation before release blocks it; already delivered information cannot be recalled.
6. Authority sees the response associated with its requested student and purpose. It still cannot retrieve the full case, initial case summary, meeting notes or their decryption keys.

## Who can see what?

| Role | Access |
|---|---|
| Student | Own case, initial summary, dated meeting notes, assigned counsellor and explicit sharing request |
| Counsellor | Own assigned students’ cases/notes, addressed student requests, drafts and approved responses |
| Authority | Basic enrollment identity/assignment, its student-specific requests, and released approved responses |
| Case-system admin | Encrypted storage/metadata through the API; no content private-key fixture |
| Oversight | Audit and consistency checks; no content private-key fixture |

**Initial case summary** is the opening overview. **Meeting notes** are dated follow-ups. Both are confidential to the student and assigned counsellor and are never automatically copied into a response.

## Encryption and audit

The browser encrypts case content, meeting notes and pending drafts using fresh AES-256-GCM keys wrapped with per-account RSA-OAEP-SHA256 keys. Authority receives a separately encrypted approved response after consent and release. Administrative request identities/purposes and ownership are server-visible metadata.

Records, consent and audit mutations commit together in one local JSON journal. A persisted hash chain checks links, record identifiers, request/draft coverage and consent commitments. `/verify.html` shows a redacted loopback-only view with no case/student/request IDs, actors, envelopes or tokens.

These are server-reported local consistency checks. The executable does **not** run Hyperledger Fabric, independent endorsements, external anchoring or zk-SNARKs. The Fabric and anonymous-referral documents in this repository are historical/target design notes, not the current executable contract.

## Limits

Credentials are published synthetic fixtures, and the provisioning server knows the passwords used to encrypt private-key fixtures. A host administrator can recover keys and rewrite both data and audit. This is not zero knowledge, real college authentication, production key custody or independent tamper-proof history. Authorized readers can copy content, and human review must prevent excessive disclosure. Structural checks cannot certify the meaning of encrypted text.

The current demo supports one immutable response proposal and one release per case, except explicit replacement of an obsolete general-request proposal during upgrade. Reassignment, institutional enrollment, Authority follow-up replies, emergency disclosure, multi-process database use and crash/power-loss durability are outside this local executable.

## References

- [Current HTTP contract v0.5](demo/HTTP-CONTRACT-v0.5.md)
- [Threat model and test evidence](SECURITY.md)
- [Demo walkthrough and tests](demo/DEMO.md)
- [Historical/target system design](SYSTEM_DESIGN.md)
- [Fabric target notes](HYPERLEDGER.md)
