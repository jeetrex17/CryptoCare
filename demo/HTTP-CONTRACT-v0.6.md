> Historical v0.6 contract, superseded by [v0.7](HTTP-CONTRACT-v0.7.md). Authority-targeted requests are retired.

# CryptoCare HTTP contract v0.6 — Fabric-backed runtime

This contract defines the runnable application. Record encryption and student-specific request behavior from v0.5 remain, but workflow authority and audit commitments now live in real Hyperledger Fabric. The legacy local hash chain is retained for validating/migrating old journals and reference unit tests; it is not a runtime substitute for Fabric.

## Runtime and identity

`CRYPTOCARE_FABRIC_CONFIG` is required by the server executable. Its absence or an unavailable/unverifiable network prevents startup/protected operations. The launcher prepares the official native Fabric 2.5.16 development network. It does not use or require Docker.

`POST /api/login {username,password}` returns `{token,role,account_id,notice,profile}` using published synthetic account fixtures. `GET /api/session` returns the authenticated server-derived role/account/profile; `POST /api/logout` revokes the token. Session/key endpoints and logout do not require an available ledger, so logout remains possible during an outage. Idle/absolute server expiry and the fixed one-hour reload-session deadline are unchanged.

The browser retains a tab token in sessionStorage and the current account's nonextractable CryptoKey handle in IndexedDB. It never caches a password, raw private-key bytes or decrypted case content. Every reload revalidates the account/role with the server. See the [demo guide](DEMO.md) for tab restoration/expiry limitations.

Fabric certificates are separate from browser encryption keys. The backend signs Gateway proposals with the development Fabric identity mapped to the authenticated fixture action. Chaincode independently derives role/account from the signed X.509 MSP identity. The local operator controls this custodial fixture wallet; it does not prove personal student key custody or real institutional enrollment.

## Record API and authorization

| Route | Behavior |
|---|---|
| `GET /api/students` | Assigned counsellor's students eligible for a new case |
| `GET /api/authority-students` | Authority's fixed enrollment identity/assignment directory; no counselling-case existence flag |
| `GET /api/state?case_id=…` | Authorized case list and current selected-case state; students own only, counsellors assigned only, Authority released only |
| `POST /api/case {case_id,student_id,envelope}` | Assigned counsellor creates one case per student; server-derived assignment and exact recipient set; no automatic consent request |
| `GET /api/case?case_id=…` | Owning student/assigned counsellor only; Authority denied |
| `POST /api/notes {case_id,note_id,envelope}` | Assigned counsellor appends a dated note encrypted for that student and counsellor |
| `GET /api/notes?case_id=…` | Case participants only; dates/text remain inside ciphertext |
| `GET /api/keys/public` | Public encryption-key directory |
| `GET /api/keys/me` | Signed-in account's password-encrypted private fixture only; cross-role/account override denied |
| `GET /api/storage` | Case-system admin's encrypted storage/metadata view; no content key fixture |

Ciphertext stays in the off-chain encrypted snapshot; names, student numbers, request purposes, case/meeting/referral text and encryption keys are never sent to Fabric by the normal application. Fabric holds random record IDs, opaque fixture-account references and content/ownership commitments.

## Sharing workflow

1. `POST /api/authority-requests {request_id,student_id,message,counsellor_id?}` requires Authority. The server resolves the enrolled student and assigned counsellor; a conflicting supplied counsellor is rejected. Message/purpose stays off-chain, with its commitment and student/counsellor references on Fabric.
2. `GET /api/authority-requests` is Authority/addressed-counsellor only. It returns request metadata plus `status`: `requested`, `awaiting_consent`, `approved`, or `released`. Only released requests include `released_case_id`. No pending draft, proposal ID, approval envelope or unreleased case association is returned to Authority.
3. `POST /api/consent-request {case_id,proposal_id,authority_request_id,envelope,replaces_proposal_id?}` requires the assigned counsellor and a request for that exact student. Draft ciphertext recipients are the student and counsellor only. A revision requires a fresh proposal ID and the matching current replacement ID, cannot switch its targeted Authority request, and is rejected while approved or after release. Earlier encrypted revisions are preserved.
4. `GET /api/consent-request?case_id=…` is case-participant only and returns `{request:null}` or the current proposal, its source Authority request and encrypted draft. Authority cannot call it.
5. `POST /api/consent {case_id,proposal_id,granted:true,envelope}` requires the owning student, current proposal and a separately encrypted release envelope for Authority+counsellor. Approval commits the exact envelope hash on Fabric. Wrong/stale proposal approval is rejected.
6. `POST /api/consent {case_id,proposal_id,granted:false}` revokes before release and removes the approved commitment. It cannot revoke delivered information.
7. `GET /api/referral-preview?case_id=…` lets the assigned counsellor decrypt/review the approved envelope. Release uses `POST /api/referral {case_id,envelope}`; the counsellor and exact current approved hash must match atomically in chaincode. Replaced content, missing consent, wrong student/counsellor or revoked approval cannot release.
8. `GET /api/referral?case_id=…` returns a released approved response to its authorized readers. Authority cannot obtain the full case, meeting notes or their content keys.

Fabric transaction signers, assignment constraints, expected state version and MVCC independently enforce the transitions. Encryption structure and human review are still necessary; Fabric cannot certify the meaning of opaque encrypted text. One current proposal and one released response per case remain the MVP limit.

## Atomicity, failures and recovery

The application writes a mode-0600 prepared encrypted snapshot before submitting to Fabric. It installs that snapshot only after confirmed valid commit and matching committed state across the three organization peers. The complete snapshot and each record/ownership commitment are checked before protected reads.

A rejected/unavailable/unconfirmed Fabric mutation returns **503** and never becomes a JSON-only success. A preparation whose commit is uncertain is retained. A later request/startup reconciles it: committed state rolls forward; an uncommitted preparation is retired without changing current data. Interrupted installation or an altered cache fails closed until a matching committed preparation/backup is available. Never automatically retry an uncertain business operation without reloading/reconciling its state.

Protected reads and public verification return 503 when the required peers cannot be checked. Already committed reads may remain available when only the orderer is down; writes still fail. Permission failures remain 403/404, malformed inputs 400, and business conflicts 409 where detected before submission. A concurrent ledger conflict cannot install stale local state.

## Audit and public verification

`GET /api/audit` is counsellor-scoped or global for Oversight. It reports actual Fabric state history and commit receipts: transaction ID, block number/hash, previous block hash, validity and endorsing MSPs. The required policy is **AND(CareMSP.peer, OversightMSP.peer)**. Receipt verification checks transaction validity, block data hash, endorsement signatures/trust roots and agreement across all three peers.

`GET /api/public/chain` is unauthenticated and registered only for a loopback-bound server. Its explicit DTO exposes sequence, event type/time, Fabric transaction ID, block number/hash, previous block hash, adapter `hyperledger-fabric` and endorsing organization names. It excludes case/note/request IDs, application actor references, ciphertext hashes, envelopes and tokens. It reveals activity counts/timing; it is not metadata-anonymous.

Both integrity responses identify `adapter:"hyperledger-fabric"`, `channel:"cryptocare"`, `verified_peers:3`, validity/checks and the development-network limitation. Each displayed entry is a transaction; several transactions can share a block and other channel traffic may occur between entries. The browser displays proofs returned by the backend; it does not independently connect to or administer peers.

## Migration and preservation

No ciphertext/RSA key migration is required for compatible v0.3+ data. Keep the existing database and adjacent `.keys.json` vault. Explicitly pass `--migrate-to-fabric` once when importing a populated local journal. The importer validates local self-consistency and commits a migration checkpoint of current state; it does not manufacture historical Fabric transactions for earlier local events. Already released historical records remain readable without gaining new identity metadata.

Subsequent starts omit that flag and require the same Fabric ledgers/identity material plus the matching off-chain snapshot/vault. `--fresh` creates a separate dataset namespace and never resets the shared Fabric network. `network/manage.py down` stops processes and retains ledgers; there is no automatic network reset command.

This is a single-host development network with one Raft orderer, fixed fixture identity mapping and custodial keys. It is not a production high-availability or independently administered college deployment. [Security assumptions and tests](../SECURITY.md), [actual network architecture](../HYPERLEDGER.md).
