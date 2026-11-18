# CryptoCare HTTP contract v0.7 — counsellor-initiated private referrals

Supersedes v0.6's student-targeted Authority request flow. The actual Fabric-backed runtime, encryption formats, account sessions, ownership checks, prepared-commit recovery and verified receipt formats are retained. The chaincode definition is version 2.0; lifecycle upgrade preserves existing state and history.

## Workflow

1. Assigned counsellor opens an existing case and creates a private referral draft. No Authority request, student roster or selection by Authority is involved.
2. Owning student reviews the exact decrypted text. Approval is optional and binds the current proposal and exact encrypted release envelope.
3. Counsellor releases that unchanged approved envelope. Revoked/stale/wrong-student approvals and altered release text cannot authorize release.
4. Authority receives only the released encrypted referral under a random case reference. Student name, account ID, student number, contact details, case/meeting content, pending drafts and consent statuses are not included in its API view.

The normal browser flags known student names, student-number patterns, email addresses and phone numbers before encrypting a draft/revision and before approving it. Both people must review indirect identifying details. This is a usability guard; the server cannot inspect encrypted content or prevent a modified client from sharing identifying text. Raw ledger/fixture access is privileged and outside this application-level identity boundary. This is not proof of semantic anonymity or zero knowledge.

## Active routes

| Route | Behavior |
|---|---|
| `POST /api/login`; `GET /api/session`; `POST /api/logout` | Existing published synthetic account authentication, verified reload and revocation |
| `GET /api/students` | Counsellor's eligible assigned students for case creation; other roles denied |
| `GET /api/state?case_id=…` | Student's own case; counsellor's assigned cases; Authority's released random references only. Authority case objects contain only `case_id` |
| `POST /api/case {case_id,student_id,envelope}` | Assigned counsellor creates one encrypted case per student; no automatic draft/consent |
| `GET /api/case`; `GET/POST /api/notes` | Existing case-participant authorization and exact encryption recipient checks |
| `POST /api/consent-request {case_id,proposal_id,envelope,replaces_proposal_id?}` | Assigned counsellor only. No `authority_request_id`; nonempty legacy request IDs are rejected. Ciphertext recipients: owning student + assigned counsellor |
| `GET /api/consent-request?case_id=…` | Participants only; `{request:null}` or proposal ID, encrypted draft and `legacy_identity_request` flag. No Authority access |
| `POST /api/consent {case_id,proposal_id,granted:true,envelope}` | Owning student approves exact current proposal; release-envelope recipients Authority + assigned counsellor |
| `POST /api/consent {case_id,proposal_id,granted:false}` | Owning student revokes before release, including old identity-based proposals |
| `GET /api/referral-preview` | Assigned counsellor reviews current approved anonymous proposal only |
| `POST /api/referral {case_id,envelope}` | Assigned counsellor releases exact current approved envelope atomically |
| `GET /api/referral?case_id=…` | Authority or assigned counsellor; DTO contains only `case_id` and approved `envelope`, never Authority-request linkage/student metadata |
| `GET /api/keys/public`; `GET /api/keys/me` | Existing minimal role/account key directory; own password-encrypted private fixture only |
| `GET /api/audit`; `GET /api/storage` | Scoped protected audit or ciphertext-admin inspection, with existing role boundaries |
| `GET /api/public/chain` | Existing loopback-only redacted actual Fabric proofs; no case/note/request IDs or actor/content commitments |

`/api/authority-students` and `/api/authority-requests` return **410 Gone** for authenticated callers for all methods. They expose neither current nor historical targeting. Chaincode also rejects new `AUTHORITY_REQUEST_CREATED` transactions, including direct Gateway submissions.

## Revisions and historical records

Pending/revoked drafts require a fresh proposal ID and exact current `replaces_proposal_id`. Approvals lock editing until revoked; released referrals cannot be changed/recalled. Old revisions and hashes remain verifiable.

Historical Authority requests stay in the encrypted snapshot's administrative history and Fabric commitments for integrity; they are not returned by the retired routes. Older identity-based pending proposals are explicitly marked. They cannot receive new approval/release. A student can revoke an existing approval, and the counsellor can reissue with no Authority request, followed by fresh student review/consent. Already released historical records remain readable, with identity metadata removed from current Authority DTOs. Previously disclosed plaintext identities cannot be erased from a recipient's knowledge.

## Fabric integrity and availability

CareMSP AND OversightMSP endorse each workflow write. Three organization peers must agree on committed metadata and receipts; no JSON-only runtime fallback. Durable prepared snapshots reconcile interrupted commits, and writes remain unconfirmed/503 until valid commit is established. Peer outages fail protected reads/verification closed; logout remains available. Permission errors, malformed inputs and pre-submission conflicts remain 403/404, 400 and 409 respectively.

The horizontal Verify trail displays actual transactions, which may share blocks or have intervening unrelated channel traffic. Arrow buttons, keyboard left/right navigation, internal scrolling and proof disclosure controls do not alter permissions or substitute visual claims for backend checks. Failed, missing and in-flight verification removes stale green results.

Single-host development topology, custodial published fixture identities and one Raft orderer remain explicit limits. See [SECURITY.md](../SECURITY.md) and [HYPERLEDGER.md](../HYPERLEDGER.md).
