# CryptoCare HTTP contract v0.2

> Historical contract. Superseded by [v0.3](HTTP-CONTRACT-v0.3.md) for account ownership, case selection, key directories and exact referral consent.

This replaces the role-minting part of v0.1.2. Existing case, consent, referral, notes, audit, storage and redacted loopback Verify schemas and role permissions are unchanged. Historical v0.1 documents are not the current login contract.

## Accounts and sessions

POST `/api/login` accepts `{ "username": "student", "password": "demo-student-01" }`. A successful response is `{ "token": "random bearer token", "role": "student", "notice": "separate synthetic account login, not college authentication; synthetic data only" }`. Roles come only from the fixed account table. Any client-supplied role is ignored. Missing fields/malformed JSON: 400. Wrong credentials: generic 401. Five failed attempts per username and source IP per minute are allowed, subsequent attempts return 429. A different account on the same IP is not locked out. This small local limiter is not distributed abuse protection. Five wrong attempts for a known username temporarily lock that demo persona for that source IP, including correct attempts, until the one-minute window clears. Wait one minute and retry; use another account meanwhile.

All protected endpoints require `Authorization: Bearer <token>`. Tokens are random 256-bit, memory-only, expire after 60 minutes without protected API use and after 8 hours absolutely. Every successful protected API authentication, including GET `/api/session`, slides the idle timer. The UI does not poll it, so background polling cannot keep an idle presentation signed in. GET `/api/session` returns `{ "role": "student" }`. POST `/api/logout` revokes that token and returns `{ "logged_out": true }`. Expired/revoked/restarted tokens return 401 on every protected endpoint. Unsupported methods return 405 after authentication. The old `/api/demo-session` returns 404 and never mints tokens.

The browser retains token, unlocked nonextractable private CryptoKey and decrypted data in memory only. Reload requires login. Logout revokes server token, then replaces the document; pagehide drops key/token references and clears the workspace. API 401 clears the workspace. The UI ends the presentation session after one hour even if busy; this is a conservative browser limit, separate from server idle/absolute expiry. Refresh workspace reloads current data for the same role, not another identity.

## Key endpoints

GET `/api/keys/public`: authenticated, read-only. Response `{ "public_keys": { "student": "base64 SPKI DER", "counsellor": "base64 SPKI DER", "authority": "base64 SPKI DER" } }`. No private fields. POST and other methods: 405.

GET `/api/keys/me`: authenticated. Response `{ "role": "student", "key": { "public_key": "base64 SPKI DER", "salt": "base64 16 bytes", "iv": "base64 12 bytes", "encrypted_private_key": "base64 AES-GCM ciphertext with tag", "iterations": 210000 } }`. It returns only the token's account fixture. Query `role` naming another account: 403. Oversight/case-admin: 403, no private key. No write endpoint.

Browser derives AES-256-GCM from the submitted fixture password using PBKDF2-SHA256, 210000 iterations, per-account random salt. It decrypts PKCS8 with account-role UTF-8 as authenticated additional data, imports RSA-OAEP-SHA256 with `extractable:false`, and zeros the temporary PKCS8 bytes. Only its own private key is loaded; the other public keys can wrap fresh content keys. Case/note recipients stay Student+Counsellor, referral stays Authority+Counsellor.

## Paired persistence and migration

The server generates the three synthetic RSA-2048 fixtures once, storing only password-encrypted private PKCS8 fixtures in `<DB>.keys.json`, mode 0600, outside web assets. The journal has a random generation ID and SHA256 binding to the canonical public-key map. The vault includes the same generation ID. Restart checks generation and public-key binding and never overwrites an existing vault. Missing vault for a bound/populated journal, mismatch, corrupt vault, legacy generation-less journal, bad permissions or vault under web causes startup failure. Restore both matching files or run `python3 run.py --fresh`. Fresh uses a new temporary directory for both DB and vault without deleting earlier files. Do not copy only one of the pair.

Older all-role-browser records cannot be silently rekeyed. Start fresh once after updating. Normal restart of a v0.2 pair retains account keys and decryptable records but clears server sessions. Only explicitly listed UI assets can be served; key-vault filenames and traversal cannot expose vault files. Responses use no-store. Request bodies/tokens/passwords/private fixtures are not logged.

## Honest limits

All credentials are published synthetic fixtures. The server provisions the keys and knows their fixture passwords. Anyone with another fixture credential can log in as that synthetic account. Local server administrators can obtain keys and rewrite records/history. Role isolation protects the normal account experience and API boundaries; it is not zero knowledge, real person identity, real college authentication, multi-student authorization, a distributed ledger, or production security. One synthetic student/counsellor/authority per demo. Never enter real student/health data. No deployment, TLS account service, password recovery, production key management or emergency identity release is supplied.
