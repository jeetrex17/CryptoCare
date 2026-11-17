# CryptoCare additive contract v0.1.2 (implemented additive contract)

Apply after the v0.3.1 baseline passes integrated tests. No change to current case/referral/consent routes. These are the final two bounded features before the next tested release.

## Append-only dated notes

- POST /api/notes: counsellor only; body {case_id,note_id,envelope}. note_id is note_ followed by 32 lowercase random hex characters, generated in browser before encryption. Existing matching case required. Duplicate note_id returns409 without event. Successful write201 {event}.
- GET /api/notes?case_id=X: required query; missing400, unknown404. Student/counsellor only;200 {notes:[{case_id,note_id,envelope}]}. No date query/filter. Absent case404; others403. The single synthetic student/counsellor pair follows current documented full-case access. Authority gets neither envelopes nor wrapped keys.
- Each envelope uses existing AES-256-GCM+RSA-OAEP-SHA256 shape with exact student+counsellor wrapped recipients, fresh AES key and IV. Encrypted plaintext is {date:"YYYY-MM-DD",text:"..."}. Browser validates date and displays/group-sorts decrypted notes by date, stable insertion order on ties. Date never appears in API plaintext, store metadata, public chain or audit. Event timestamp still records append time, not session date.
- No edit/delete, future-version workflow, Authority access or new consent meaning. Initial case note stays intact.
- CASE_NOTE_ADDED audit event includes random case_id/note_id and ciphertext_hash for internal audit only. Per-note integrity coverage must be bidirectional with single-lock snapshot. Journal persistence and mutation+event atomicity match existing corrected core.
- GET /api/storage may include notes ciphertext envelopes/IDs for case-admin, never decrypted date/text. Exact recipient sets and shape validated server-side. 200KiB request cap. Errors as existing routes.

## Loopback-only Verify view

GET /api/public/chain, no bearer token. Only enabled when server bind address is loopback (127.0.0.1 or ::1); fail closed/disable endpoint otherwise. No deployment implied.

Response:
```
{
 "events":[{"seq":1,"event_type":"CASE_CREATED","timestamp":"...","previous_hash":"...","event_hash":"...","adapter":"local-hash-chain"}],
 "integrity":{"valid":true,"checks":[{"seq":1,"event_type":"CASE_CREATED","valid":true}],"adapter":"local-hash-chain","warning":"Local simulation, not Fabric or external anchoring. An administrator can rewrite both records and audit history."}
}
```

Redact all case/note/record IDs, actor IDs/roles, ciphertext_hash, envelopes, wrapped keys, consent payloads, tokens and ID-bearing coverage labels from every nested field. Coverage checks map to a generic sequence/check category without IDs. Use an explicit response DTO, not blacklist deletion. Event types/timestamps still reveal activity, so this endpoint is only for loopback synthetic demonstration, not a production counselling feed.

UI: five sample role cards with Enter action, existing demo-session; one Verify local chain link on entry. Neutral role entry; full limits in accessible details and presenter notes. No password forms. Show local structure/current-store check result, never external proof or administrator rewrite immunity.

Tests: existing baseline unchanged; note permissions/duplicate/recipient validation/date absent from ciphertext metadata+audit+public response/restart/tamper/deletion/missing-event coverage; public response recursively excludes sensitive fields, missing-record/truncated-history result remains false, nonloopback disabled. UI date grouping after decrypt and Authority no note access.
