# CryptoCare runnable prototype

Synthetic data only. Local prototype, not a college service. Browser encryption is real; authentication is a sample role selector and the audit is a local hash chain, not Hyperledger Fabric.

## Run

Requires Python 3 and Go 1.26.6 or newer. No paid services or secrets.

```sh
cd demo
python3 run.py --fresh
```

Open http://localhost:8080. Keep that hostname and browser profile: keys are stored in that browser's IndexedDB and ciphertext in the local server database. A new profile cannot decrypt a previous profile's records. `--fresh` creates a new database without deleting existing files. Without `--fresh`, the database is `data/synthetic-demo.json`. Ctrl+C stops the server. No network connection is needed after the Go toolchain is installed; browser assets use no CDN.

## Two-minute walkthrough

1. Choose Counsellor. Create the prefilled fictional case. Encryption happens before the request reaches the server.
2. Choose Student. Read the same protected case, then approve anonymous academic-support sharing.
3. Choose Counsellor. Review the minimum-information referral and publish it with a fresh encryption key. Identifying details must not be included.
4. Choose Authority. Read the referral. Click "Try to open the full case" and show HTTP403. Authority received no wrapped case key.
5. Choose Case admin. Show ciphertext storage, no readable student or note.
6. Choose Oversight. Show local hash checks and event history. This is not a distributed ledger or independent endorsement network.

No referral before consent; consent may be revoked before release, but a delivered/decrypted referral cannot be recalled. No emergency identity-disclosure route exists.

## Tests

```sh
go test -race ./...
go vet ./...
mkdir -p bin
go build -o bin/cryptocare-server ./cmd/cryptocare-server
npm ci
npx playwright install chromium
npm test
```

The browser test starts its own isolated server/database. It checks encrypted payloads, student/counsellor decryption, consent/referral flow, Authority403, absent Authority case key, distinct referral key, AES-GCM tamper rejection, keyring persistence and mobile overflow. Go tests cover endpoint policy, malformed/duplicate failures, persistence, audit tamper/deletion/truncation coverage, atomic consent/referral and failed-write rollback. Browser tests need Node.js and Playwright installation; normal presentation does not.

## Honest boundaries

- One synthetic case and one assigned student/counsellor pair, not multi-user production authorization.
- All sample persona keys reside in one browser keyring so the presenter can switch roles. This is not isolated user devices, real college login, production session expiry or secure account recovery.
- RSA-2048 OAEP SHA256 wraps fresh AES-256-GCM keys. Private CryptoKeys are nonextractable. A compromised browser or authorized reader can still copy plaintext.
- The minimal case envelope combines fictional identity and note. Separate identity-mapping encryption/key rotation is not implemented.
- The local audit persists with records and compares stored-envelope hashes. An operator who rewrites both history and store can defeat it. No real Fabric network, endorsements, zero-knowledge proofs or external anchor is running.
- Human review is required for indirect identifiers in referrals. The direct-identifier check is deliberately limited.
- Do not expose the server or enter real student/health data. No production readiness claim.

## Append-only session notes and local Verify

After creating a case, the counsellor can append session notes with a date. The browser encrypts both date and text with a fresh AES key and IV and wraps that key only for student and counsellor. Both can read notes; only the counsellor can append. The initial case note stays unchanged. Notes display latest session date first and retain insertion order for a shared date. No edit, delete or server-side date filtering exists.

The role-entry page links to `/verify.html`. It requires no bearer token and shows a redacted local audit response. The backend enables `/api/public/chain` only for a loopback bind. It exposes event types and append times, chain hashes and check status, but no case/note IDs, actor roles, ciphertext hashes, keys or envelopes. It is a server-reported current-store check, not independent proof or an external anchor. The exact warning is shown on the Verify page.

Additional browser checks cover three encrypted session notes, stable date grouping, student read-only UI, Authority read/write403, distinct note IVs and wrapped keys, absent date/text in the persisted journal, and redacted unauthenticated Verify on desktop/mobile. Go tests cover notes restart, duplicate validation, recipient sets, tamper/deletion/missing-event coverage and nonloopback refusal.


## Referral consent preview

Before approval, Student sees the exact fixed request and its destination, Authority / academic support office. Name, student ID, full case and session notes are excluded. Counsellor reviews the same read-only text and the browser sends that shared request, not an editable field. Changing the request requires a future proposal/reapproval workflow. This small demonstration does not claim production content-bound authorization: the backend's policy gate is a case-level boolean under sample role sessions.

## Optional fixture login route

The UI uses `/api/demo-session` for role entry. An optional `/api/login` route also accepts the published synthetic fixture personas in [DEMO-CREDENTIALS.md](DEMO-CREDENTIALS.md). These are not secrets or college authentication. Login failures are limited to five per minute per client. Neither route is production identity management.

JSON snapshots use a temporary-file rename and survive tested normal restarts. No fsync is performed; power-loss/crash durability is not guaranteed. No zk-SNARKs are needed or implemented.
