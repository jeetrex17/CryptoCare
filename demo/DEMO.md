# CryptoCare local presentation

## Run

Install Python 3 and Go 1.26.6+, then from the repository:

```
cd demo
python3 run.py --fresh
```

Open http://localhost:8080 in the laptop browser. No npm, CDN, secrets or external service is needed to present after Go is installed. Leave the terminal running. Use `--port 8081` if port 8080 is occupied. The launcher prints a local address; paste it in the browser if the terminal does not make it clickable.

This v0.4 update adds explicit Authority requests, case-specific counsellor drafts and student consent requests, personalized account headers and assigned care contacts. Existing v0.3 case data and keys remain compatible; restart the server after updating. Start with `--fresh` once after updating from the v0.2 or older demo. Old all-persona browser keys cannot decrypt new records or be migrated silently. `--fresh` creates a new temporary DB and matching key vault, leaving old files alone. Without `--fresh`, the runner uses demo/data/synthetic-demo.json and its adjacent .keys.json vault. Keep those files together. A normal restart of a v0.4 pair retains records/keys and requires signing in again. A different browser can now decrypt for its own account after login. Missing/mismatched files fail startup rather than replace keys. Restore the matching pair or use `--fresh`.

## Presenter accounts

See DEMO-CREDENTIALS.md for all eight published fixture usernames/passwords. These are not secrets or real user accounts. Use Counsellor first, then log out before signing in as another account, or use separate browser profiles for simultaneous role views. A role has its own screen; permissions additionally require the signed-in account to own the case or be its assigned counsellor. Refresh workspace fetches updates for the same account. Browser reload requires signing in again. Logout revokes the server token and clears the page. Server tokens expire after 60 minutes without API activity and 8 hours absolutely; the browser conservatively signs out after one hour total. Sign in again if a rehearsal runs longer. Five wrong password attempts temporarily block that username on this source IP; wait one minute before retrying, or demonstrate another account meanwhile. There is no heartbeat polling to extend the idle limit.

## Rehearsal

1. Student: the header shows the account’s actual name/ID and role; “Your counsellor” shows the assigned provider even without a case.
2. Counsellor: select an eligible assigned student and write their confidential case note. Case creation does not ask for consent. The student sees “No consent request”.
3. Authority: select a counsellor and send a general information request with no student identifiers. This does not reveal any student or case to Authority.
4. Assigned counsellor: select the case, choose the addressed Authority request, write an anonymous referral specific to this student, and choose “Ask student for consent”. Different students can have different referrals.
5. Owning student: review the Authority purpose and exact proposed referral. Approve or leave unapproved; revoke before release if needed. The proposal is confidential to the student/counsellor until release.
6. Assigned counsellor: review the approved text, confirm privacy, and choose “Release approved referral”. The server rejects skipped steps, wrong proposal IDs and altered approved content.
7. Authority: only released anonymous referrals appear. Full-case and note access are denied.
8. Case admin inspects ciphertext; Oversight inspects audit. Loopback Verify shows redacted global local consistency checks without case/note/request IDs, actors, envelopes or tokens.


A released referral cannot be recalled. Authority replies and emergency identity release are outside the demo. One case per student, one referral per case. Counsellor-2 can create only Leena’s case. Student-2 can decrypt only Arjun’s case and notes.

## What the demo does and does not prove

Actual browser AES-256-GCM, fresh per-record keys and RSA-OAEP-SHA256 wrapping; account-derived backend roles; account-only private fixture delivery; encrypted persisted cases/notes/referrals; atomic journal/audit updates and a persisted local hash chain. Tests cover authorization, consent lifecycle, tampering, rollback/restart and current-store coverage checks.

All credentials are published synthetic fixtures. The local server creates the fixture RSA keys and knows their passwords; it stores password-encrypted private fixtures separately from ciphertext records, mode 0600 outside the web folder. A browser unlocks only its signed-in fixture in memory and imports a nonextractable key. This is not zero knowledge or production key management. Anyone knowing another fixture credential can sign in as that account. Administrators can recover fixtures and rewrite both data and audit. There is no real college authentication, production enrollment or assignment administration, TLS hosting, Fabric network, independent endorsement, zk-SNARK or external anchor. Avoid production/security claims. Use synthetic data only, never student/health information. Normal restart is tested; power-loss durability is not promised.

The current HTTP contract is [HTTP-CONTRACT-v0.4.md](HTTP-CONTRACT-v0.4.md). [SECURITY.md](../SECURITY.md) maps threat scenarios to tests and limitations. Older contracts are retained as history and their role-picker clauses are superseded.

## Tests

```
go test -race ./...
go vet ./...
go build -o bin/cryptocare-server ./cmd/cryptocare-server
npm ci
npx playwright install chromium
npm test
```

Browser tests create a temporary loopback server and remove its synthetic data. Screenshots go under evidence/. Backend tests cover the prior policy/storage/audit suite plus account login, throttling, expiry/logout replay, wrong-account key denial, fixture encryption, paired generation binding and no-overwrite restarts. Browser E2E covers the full case/notes/consent/referral/audit/Verify flow with real crypto, separate-browser Student access, no role switching, mobile layout, nonextractable private keys and tamper rejection.
