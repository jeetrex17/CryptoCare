# CryptoCare demo HTTP contract proposal v0.1

Status: proposed for peer acceptance, not a shared-main change.

## Scope and source decisions

The current README, SYSTEM_DESIGN.md and system_desgin_diagramed.md select browser/device-side encryption, encrypted off-chain storage and an audit-only Fabric architecture. BLOCKCHAIN.md describes an older conflicting PDC architecture. Use the selected current design; do not claim PDC or live Fabric implementation.

Friendly system design section 12 leaves referral consent/legal basis to college policy. For this synthetic presentation only, choose a strict explicit-student-consent gate. This is a demo policy, not a claim about college rules. No emergency identity release.

## Transport

Same-origin HTTP on localhost, JSON requests/responses. Static UI served from /, /style.css, /app.js. Listen on 127.0.0.1 only by default. Content-Type application/json; no-store on API responses. Max request 200 KiB. Bearer session token from demo-session on all other API calls.

All base64 values use standard padded base64. Envelope shape:

```json
{"algorithm":"AES-256-GCM+RSA-OAEP-SHA256","iv":"BASE64_12_RANDOM_BYTES","ciphertext":"BASE64_CIPHERTEXT_WITH_GCM_TAG","wrapped_keys":{"student":"BASE64_RSA_WRAPPED_AES_KEY","counsellor":"BASE64_RSA_WRAPPED_AES_KEY"}}
```

Fresh random AES-256 key and 12-byte IV per envelope. RSA-2048 OAEP SHA256 wrapping. Case recipients exactly student+counsellor. Referral recipients exactly authority+counsellor, with a different random AES key. No key or plaintext sent to server. The simplified case envelope includes both synthetic identity and note; separate mapping-key envelope is deferred and explicitly documented. No real names/records permitted.

## Roles

student, counsellor, authority, oversight, case-admin. One synthetic student and one assigned counsellor. No multi-user ownership claims. Role picker intentionally switches demo personas, not college authentication. Browser demo harness holds all persona keys in IndexedDB; not production device/key isolation. Nonextractable private CryptoKeys; no keys in server storage.

## API

POST /api/demo-session {role} -> 200 {token,role,notice}. Unknown role 400. No password required, deliberate harness.

GET /api/state -> 200 {role,has_case,has_referral,consent:{granted:boolean,case_id:string|null}}. No plaintext/keys.

POST /api/case {case_id,envelope} -> 201 {event}. counsellor only. case_id = case_ plus 32 random hex characters. One case per presentation. Second case 409. Event CASE_CREATED. Server validates envelope shape and exact recipient set.

GET /api/case -> 200 {case_id,envelope}. student or counsellor only; otherwise 403; absent case 404.

POST /api/consent {case_id,granted:boolean} -> 200 {consent:{granted,case_id},event}. student only. Matching existing case required. Consent starts false. Student can grant or revoke before referral release. Event REFERRAL_CONSENT_GRANTED / REFERRAL_CONSENT_REVOKED, containing no plaintext. Revocation after referral release 409 with explanation that an already delivered/decrypted referral cannot be recalled. Consent is scoped only to the anonymous academic-support referral for this case, not full case or identity disclosure.

POST /api/referral {case_id,envelope} -> 201 {event}. counsellor only. Matching case + granted consent required; missing consent 403. Exact recipients authority+counsellor. One referral; duplicate 409. Event CASE_REFERRED. UI requires human review for direct/indirect identifiers before submission, but server cannot inspect encrypted plaintext. No automatic anonymity guarantee.

GET /api/referral -> 200 {case_id,envelope}. authority or counsellor only; others 403. No referral 404, including authority before release. Authority never receives case envelope or case key.

GET /api/audit -> 200 {events,integrity:{valid,checks,adapter,warning}}. counsellor or oversight only. checks entries {seq,event_type,valid}. Event fields event_id,case_id,event_type,actor_role,timestamp,version,ciphertext_hash,previous_hash,event_hash,adapter. Consent events may omit ciphertext_hash; integrity must still verify their hash chain.

GET /api/storage -> 200 {case:{case_id,envelope}|null,referral:{case_id,envelope}|null,notice}. case-admin only. No raw keys, real user IDs, notes or identity.

Error shape {error:string}. 401 missing/invalid token, 403 wrong role, 404 absent, 409 duplicate or invalid transition, 400 malformed.

## Audit semantics

adapter = local-hash-chain, never Fabric. No real endorsements or org signatures. If example org labels shown, mark simulated explicitly. SHA256 over canonical envelope bytes needs agreement: recommend peer compute over exact stored serialized JSON and return digest; browser does not reconstruct the audit hash for verification. Entire event chain verification performed by server and tested independently. Local process administrator can rewrite both store and audit; do not claim distributed tamper resistance.

## Acceptance checks

Fresh start: authority cannot read case/referral. Counsellor creates encrypted synthetic case. Student and counsellor decrypt same plaintext in browser. Authority denied case. Referral before student consent rejected. Student grants; counsellor publishes minimal anonymous referral with distinct key. Authority decrypts referral only and cannot unwrap case AES key. Case admin sees ciphertext only. Oversight audit contains no identity or notes. A modified ciphertext fails hash comparison and AES-GCM authentication. Duplicate submissions and invalid transitions do not append successful audit events.

## Ownership

Our side: static UI, browser crypto, IndexedDB keyring, end-to-end tests, launcher, demo guide/fallback. Peer: Go service, persistence, session role checks, consent transition checks, local audit, core tests. Temporary Python stub on our side is fallback only and will not overlap Go service source.
