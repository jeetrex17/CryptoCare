# CryptoCare HTTP contract v0.3

> Historical. [v0.4](HTTP-CONTRACT-v0.4.md) requires Authority initiation, counsellor drafts and explicit consent requests; v0.3’s automatic fixed-text prompt is superseded.

This is the current local executable contract. v0.1–v0.2 documents are history. Published synthetic credentials, provisioning-server knowledge of keys, and a local hash chain remain demo limits. Bind only to loopback and use fictional data.

## Accounts and ownership

`POST /api/login {username,password}` returns `{token,role,account_id,notice}`. Roles and account IDs come from the server credential table; request role fields cannot change them. `GET /api/session` returns `{role,account_id}`. See [accounts and assignments](DEMO-CREDENTIALS.md). Sessions retain the v0.2 idle/absolute expiry and logout behavior.

The server-controlled registry assigns student and student-2 to counsellor, and student-3 to counsellor-2. A case stores its student account and counsellor account. Student access requires the owner account, not merely the student role. Counsellor access requires both the recorded counsellor account and the current registry assignment. There is no client assignment override, reassignment or self-enrollment endpoint. One case per enrolled student; multiple cases per counsellor.

`GET /api/students` is counsellor-only. It returns `{students:[{id,name,student_number}]}` for assigned students without an existing case. The UI selects a roster entry rather than accepting arbitrary name/ID text. The create endpoint independently enforces eligibility and uniqueness, including concurrent requests.

## Selection and visibility

`GET /api/state[?case_id=…]` returns `{role,account_id,cases,has_case,has_referral,consent:{granted,case_id}}`. Student/counsellor lists contain only authorized `{case_id,student_id,counsellor_id}` entries. Authority lists contain only `{case_id}` for released referrals. Admin roles have no participant case list. A nonexistent or unauthorized selection returns an empty selected state without revealing the other case.

`GET /api/case?case_id=…`, `GET /api/referral?case_id=…`, and `GET /api/referral-preview?case_id=…` select a visible case. Omitting the ID works only when exactly one case is visible. Ambiguous, nonexistent or unrelated selections return 404. Students and counsellors can read the full case; Authority and admin roles receive 403. Only Authority and the assigned counsellor can read a released referral.

`POST /api/case {case_id,student_id,envelope}` requires an assigned counsellor. `case_id` is `case_` plus 32 lowercase random hex digits. A missing/unassigned/unknown student returns 403; a duplicate case ID or student returns 409. Case envelope recipients must be exactly the selected student account and authenticated counsellor account. The server derives the counsellor rather than trusting a request field.

Notes keep the v0.1.2 shape: `POST /api/notes {case_id,note_id,envelope}` and `GET /api/notes?case_id=…`. Only the assigned counsellor appends; only that counsellor and the owning student read. An unrelated account receives 404 after role checks. Note recipients must match the stored student/counsellor accounts. Notes remain append-only, with encrypted date/text and globally unique random note IDs.

## Exact referral consent

1. The owning student sees the fixed request and recipient. Their browser encrypts that request with a fresh key wrapped for Authority and the assigned counsellor.
2. `POST /api/consent {case_id,granted:true,envelope}` validates ownership and the exact recipient set, then commits the pending envelope, consent flag and consent event together. The event commits the pending ciphertext hash. An explicit boolean is required.
3. The assigned counsellor retrieves `GET /api/referral-preview?case_id=…`, decrypts and reviews the approved envelope. No other role can fetch this preview. Authority cannot fetch pending referrals through any API.
4. `POST /api/referral {case_id,envelope}` releases only the exact serialized envelope committed by the student. A changed envelope returns 409. Missing consent returns 403. Consent validation, comparison and release share one store mutation, preventing revoke/release races.
5. `POST /api/consent {case_id,granted:false}` revokes before release and removes the pending envelope. Reapproval makes a new commitment. Once released, all further consent changes return 409 because delivery cannot be recalled. A second release returns 409.

Approval does not release identity or case/notes. The server checks structure and byte equality; it cannot read opaque ciphertext to certify the plaintext or that each RSA ciphertext actually wraps the same valid AES key. The normal browser generates the fixed reviewed request; malformed or malicious authorized clients may submit unusable or identifying content. The counsellor decrypts/reviews before release. An authorized reader can always disclose content outside the application.

## Keys and persistence

`GET /api/keys/public` returns account-keyed public SPKI fixtures. Counsellors receive their key, their assigned students’ keys and Authority’s key; students receive their key, their counsellor’s key and Authority’s key. Authority receives only its own key; oversight and case-admin have no content keys.

`GET /api/keys/me` returns `{role,account_id,key}` for the token’s account. `?role=other-account` returns 403; the parameter retains its historical name. AES-GCM key-fixture additional authenticated data is now the account ID, not the role. Each of the six content accounts has its own RSA pair; no role-wide private key is shared.

A v0.2 pair cannot be silently migrated to account-bound encryption. Run `python3 run.py --fresh` once; old files are retained. Populated journals with missing/invalid account ownership or incomplete/mismatched key vaults fail startup. Normal v0.3 restart preserves all cases, notes, ownership, consent commitments, referrals and audit; sessions are cleared. Journal format 1 retains its original first-case/referral fields and adds maps for subsequent records. Ownership account IDs and the fixed synthetic roster are server-visible metadata; case/note/referral content is encrypted. This is not identity hiding from the server operator.

## Audit, storage, and HTTP defenses

`GET /api/audit` is scoped to a counsellor’s cases, or global for oversight. Integrity checks use one immutable store snapshot, check record type **and case/note ID**, verify both event-to-record and record-to-event coverage, and compare current consent/approved/released envelopes with consent history. A scoped counsellor response is a subset of the global chain; it is not a standalone contiguous chain.

`GET /api/storage` is case-admin-only. It returns ciphertext `cases`, `referrals`, and `notes`; singular `case`/`referral` aliases retain the first entry for compatibility. It exposes no private key fixtures, roster names or student numbers. Wrapped-key recipient account IDs remain visible in envelopes. The disk journal additionally contains ownership metadata.

The unauthenticated loopback `/api/public/chain` retains explicit identifier-free DTOs and checks the full store. It exposes event timing/counts and global consistency status, not cases, actors, envelopes or consent hashes. These are server-reported local checks; a host administrator can rewrite everything.

Bodies are limited to 200 KiB. Duplicate JSON names, trailing documents, excessive nesting, invalid IV/tag/wrapped-key lengths and extra envelope fields are rejected. Envelopes require AES-256-GCM + RSA-OAEP-SHA256, 12-byte IV, at least a 16-byte GCM tag and 256-byte RSA-2048 wrapped keys. Tokens, passwords and payloads are not logged. Responses use no-store; assets are allowlisted. Host/origin checks reduce hostile-site access to the loopback demo, with CSP, anti-framing, nosniff and referrer headers. The executable refuses non-loopback binding and sets HTTP timeouts. These controls do not make published fixture credentials suitable for deployment.
