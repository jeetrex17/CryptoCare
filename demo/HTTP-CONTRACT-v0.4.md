# CryptoCare HTTP contract v0.4

> Historical. [v0.5](HTTP-CONTRACT-v0.5.md) replaces general Authority requests with student-specific requests and server-derived counsellor routing. Authority knows the requested identity; case content still requires consent and release.

This is the current local executable contract. v0.1–v0.3 documents are history. Published synthetic credentials, provisioning-server knowledge of keys, and a local hash chain remain demo limits. Bind only to loopback and use fictional data.

## Accounts and ownership

`POST /api/login {username,password}` returns `{token,role,account_id,notice}`. Roles and account IDs come from the server credential table; request role fields cannot change them. `GET /api/session` returns `{role,account_id}`. See [accounts and assignments](DEMO-CREDENTIALS.md). Sessions retain the v0.2 idle/absolute expiry and logout behavior.

The server-controlled registry assigns student and student-2 to counsellor, and student-3 to counsellor-2. A case stores its student account and counsellor account. Student access requires the owner account, not merely the student role. Counsellor access requires both the recorded counsellor account and the current registry assignment. There is no client assignment override, reassignment or self-enrollment endpoint. One case per enrolled student; multiple cases per counsellor.

`GET /api/students` is counsellor-only. It returns `{students:[{id,name,student_number}]}` for assigned students without an existing case. The UI selects a roster entry rather than accepting arbitrary name/ID text. The create endpoint independently enforces eligibility and uniqueness, including concurrent requests.

## Selection and visibility

`GET /api/state[?case_id=…]` returns `{role,account_id,cases,has_case,has_referral,consent:{granted,case_id}}`. Student/counsellor lists contain only authorized `{case_id,student_id,counsellor_id}` entries. Authority lists contain only `{case_id}` for released referrals. Admin roles have no participant case list. A nonexistent or unauthorized selection returns an empty selected state without revealing the other case.

`GET /api/case?case_id=…`, `GET /api/referral?case_id=…`, and `GET /api/referral-preview?case_id=…` select a visible case. Omitting the ID works only when exactly one case is visible. Ambiguous, nonexistent or unrelated selections return 404. Students and counsellors can read the full case; Authority and admin roles receive 403. Only Authority and the assigned counsellor can read a released referral.

`POST /api/case {case_id,student_id,envelope}` requires an assigned counsellor. `case_id` is `case_` plus 32 lowercase random hex digits. A missing/unassigned/unknown student returns 403; a duplicate case ID or student returns 409. Case envelope recipients must be exactly the selected student account and authenticated counsellor account. The server derives the counsellor rather than trusting a request field.

Notes keep the v0.1.2 shape: `POST /api/notes {case_id,note_id,envelope}` and `GET /api/notes?case_id=…`. Only the assigned counsellor appends; only that counsellor and the owning student read. An unrelated account receives 404 after role checks. Note recipients must match the stored student/counsellor accounts. Notes remain append-only, with encrypted date/text and globally unique random note IDs.

## Explicit Authority → counsellor → student → release workflow

Creating a case never creates a referral, a draft or a consent request. There is no fixed referral text or prefilled clinical note. A student with no request sees “No consent request” and no approval control.

1. Authority uses `POST /api/authority-requests {request_id,counsellor_id,message}` to send an administrative request to one counsellor. `request_id` is `request_` plus 32 lowercase hex digits; the counsellor must be a known counsellor account. The trimmed message is 1–2000 bytes, must contain no student identity, and is server-visible administrative content. Only Authority can create it. `GET /api/authority-requests` returns Authority’s sent requests or only the authenticated counsellor’s addressed requests. Students/admins receive 403. No student/case is exposed to Authority by creating a request.
2. The assigned counsellor selects their case and the incoming request, then writes a **case-specific** anonymous response. Their browser encrypts `{request,authority_request_id}` for the student and counsellor only. `POST /api/consent-request {case_id,proposal_id,authority_request_id,envelope}` checks ownership and the addressed Authority request atomically, stores an immutable draft and appends `REFERRAL_CONSENT_REQUESTED`. `proposal_id` is `proposal_` plus 32 lowercase hex digits. A missing or unrelated Authority request returns 409; students/Authority cannot create drafts. A second draft for the same case returns 409. This MVP supports one immutable proposal and one released referral per case.
3. `GET /api/consent-request?case_id=…` is owner/assigned-counsellor only and returns `{request:null}` before an explicit request, or `{request:{proposal_id,authority_request,envelope}}`. Authority cannot retrieve pending drafts or the case association. The administrative source request has no student information; the draft content is encrypted.
4. The student decrypts and reviews **that case’s actual draft**, with the Authority purpose shown separately. `POST /api/consent {case_id,proposal_id,granted:true,envelope}` requires the current proposal ID; their browser re-encrypts the reviewed payload for Authority and the assigned counsellor. Approval, the exact encrypted release envelope, and its audit hash commit together. A requestless or wrong-proposal approval returns 409. `granted` must be an explicit boolean.
5. The counsellor obtains `/api/referral-preview?case_id=…`, decrypts the approved release envelope and checks it matches the requested draft. `POST /api/referral {case_id,envelope}` accepts only the exact approved serialized envelope after an explicit request and consent. Substitution or a skipped request returns 409; missing/revoked consent returns 403. Comparison and release share one store lock.
6. `POST /api/consent {case_id,proposal_id,granted:false}` revokes before release and removes the approved release envelope. The immutable original draft remains for review/reapproval. Released consent cannot be changed (409), and a second release returns 409. Already delivered information cannot be recalled.

The server validates envelope structure, request ownership, proposal identity and byte equality. It cannot certify the plaintext inside opaque encryption or correct RSA wrapping. The normal browser shows the exact custom draft and checks the re-encrypted approval against it; an authorized reader can copy data outside the app. Human review must remove direct and indirect identifiers. There is no automatic medical classification or emergency disclosure mechanism.

## Account identity and navigation

Login additionally returns `profile:{account_id,name,role,student_number?}` from server fixtures. The header shows the signed-in name/ID with the role beneath, never a shared role label as the identity. Student/counsellor case lists include authorized `student_name` and `student_number` for readable case-picker labels. Authority lists remain random case IDs only. `state.assigned_counsellor` gives the owning student `{id,name,role}` even before a case exists; unrelated roles get null. Names are synthetic fixtures. Students see their assigned care contact, the current workflow stage, incoming sharing requests and case details separately. Mobile views retain identity/contact information.

## Keys and persistence

`GET /api/keys/public` returns account-keyed public SPKI fixtures. Counsellors receive their key, their assigned students’ keys and Authority’s key; students receive their key, their counsellor’s key and Authority’s key. Authority receives only its own key; oversight and case-admin have no content keys.

`GET /api/keys/me` returns `{role,account_id,key}` for the token’s account. `?role=other-account` returns 403; the parameter retains its historical name. AES-GCM key-fixture additional authenticated data is now the account ID, not the role. Each of the six content accounts has its own RSA pair; no role-wide private key is shared.

Existing v0.3 account keys and case/notes remain compatible; no new `--fresh` is required for this update. A v0.3 approval lacking an explicit request cannot authorize a new release: the counsellor must start the new flow, which clears that obsolete approval. Already released historical referrals remain readable. Restart the server to load the new handlers. A v0.2 pair cannot be silently migrated to account-bound encryption. Run `python3 run.py --fresh` once; old files are retained. Populated journals with missing/invalid account ownership or incomplete/mismatched key vaults fail startup. Normal v0.4 restart preserves all cases, notes, ownership, consent commitments, referrals and audit; sessions are cleared. Journal format 1 retains its original first-case/referral fields and adds maps for subsequent records. Ownership account IDs and the fixed synthetic roster are server-visible metadata; case/note/referral content is encrypted. This is not identity hiding from the server operator.

## Audit, storage, and HTTP defenses

`GET /api/audit` is scoped to a counsellor’s cases, or global for oversight. Integrity checks use one immutable store snapshot, check record type **and case/note ID**, verify both event-to-record and record-to-event coverage, and compare current consent/approved/released envelopes with consent history. Administrative Authority requests are audited as `AUTHORITY_REQUEST_CREATED`; draft commitments bind the encrypted draft, proposal/case identity, and originating Authority request. Audit hashes also cover server-visible administrative metadata. A tampered/deleted source or draft causes a failing consistency check. A scoped counsellor response is a subset of the global chain; it is not a standalone contiguous chain.

`GET /api/storage` is case-admin-only. It returns ciphertext `cases`, `referrals`, and `notes`; singular `case`/`referral` aliases retain the first entry for compatibility. It exposes no private key fixtures, roster names or student numbers. Wrapped-key recipient account IDs remain visible in envelopes. The disk journal additionally contains ownership metadata.

The unauthenticated loopback `/api/public/chain` retains explicit identifier-free DTOs and checks the full store. It exposes event timing/counts and global consistency status, not cases, actors, envelopes or consent hashes. These are server-reported local checks; a host administrator can rewrite everything.

Bodies are limited to 200 KiB. Duplicate JSON names, trailing documents, excessive nesting, invalid IV/tag/wrapped-key lengths and extra envelope fields are rejected. Envelopes require AES-256-GCM + RSA-OAEP-SHA256, 12-byte IV, at least a 16-byte GCM tag and 256-byte RSA-2048 wrapped keys. Tokens, passwords and payloads are not logged. Responses use no-store; assets are allowlisted. Host/origin checks reduce hostile-site access to the loopback demo, with CSP, anti-framing, nosniff and referrer headers. The executable refuses non-loopback binding and sets HTTP timeouts. These controls do not make published fixture credentials suitable for deployment.
