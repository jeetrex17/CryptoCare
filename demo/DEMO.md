# CryptoCare local presentation

## Run

Install Python 3 and Go 1.26.6+ on Linux amd64. The first run downloads pinned, digest-verified official Fabric binaries and Go dependencies. Docker/root are not required. From the repository:

```
cd demo
python3 run.py
```

Open [CryptoCare](http://localhost:8080) in the laptop browser. After the initial build/download, no CDN or external hosted service is needed to present. The real local Fabric network remains running alongside the API. Leave the terminal running. Use `--port 8081` if port 8080 is occupied. The launcher prints a local address; paste it in the browser if the terminal does not make it clickable.

The Fabric-backed v0.6 runtime retains student-specific Authority requests and server-derived counsellor assignment. Authority knows that identity; confidential case summaries and meeting notes remain protected. Existing v0.3+ ciphertext and keys remain compatible. Import a populated local journal with `python3 run.py --db /path/to/db.json --migrate-to-fabric` once; this validates and checkpoints current commitments, without inventing old Fabric transactions. Later starts omit the migration flag. Start with `--fresh` once after updating from the v0.2 or older demo. Old all-persona browser keys cannot decrypt new records or be migrated silently. `--fresh` creates a new temporary DB and matching key vault, leaving old files alone. Without `--fresh`, the runner uses demo/data/synthetic-demo.json and its adjacent .keys.json vault. Keep those files together. A normal restart of a v0.5 pair retains records/keys and requires signing in again. A different browser can now decrypt for its own account after login. Missing/mismatched files fail startup rather than replace keys. Restore the matching pair or use `--fresh`.

To reopen the exact database from an earlier `--fresh` run, use the resume command printed by the launcher:

```sh
python3 run.py --db /path/to/your/db.json
```

`--db` requires the existing file and its adjacent `.keys.json` vault; it fails instead of silently creating empty replacement data. It cannot be combined with `--fresh`. Case data is not stored in Git. Keep both files together and keep backups outside the web directory.

## Presenter accounts

See DEMO-CREDENTIALS.md for all eight published fixture usernames/passwords. These are not secrets or real user accounts. Use Counsellor first, then log out before signing in as another account, or use separate browser profiles for simultaneous role views. A role has its own screen; permissions additionally require the signed-in account to own the case or be its assigned counsellor. Click the CryptoCare logo to update the current workspace without signing out. Browser reload restores the signed-in account and current page after server validation. A new tab starts signed out; a duplicated tab may inherit the original tab session. Logout revokes the server token and clears the page. Server tokens expire after 60 minutes without API activity and 8 hours absolutely; the browser conservatively signs out after one hour total. Sign in again if a rehearsal runs longer. Five wrong password attempts temporarily block that username on this source IP; wait one minute before retrying, or demonstrate another account meanwhile. There is no heartbeat polling to extend the idle limit.

## Using the workspace

The compact sign-in form keeps Show beside the Password label and supports Enter, keyboard navigation and a Caps Lock warning. Failed sign-in keeps the username and clears the password. Audit navigation appears only after sign-in. Account names and roles remain visible after sign-in; students see their assigned counsellor above their case.

Each role has focused pages:

- Counsellor: **Students & cases** lists assigned cases and **+ New case**. Open a case, then choose **Overview**, **Meeting notes** or **Sharing**. **Authority requests** is a separate inbox that opens the relevant student's sharing page or preselects them for case creation.
- Student: **My case** includes the assigned counsellor; **Meeting notes** shows dated follow-ups; **Sharing requests** is the separate page for reviewing, approving or revoking the exact draft.
- Authority: **Requests & status** lists requests with All, Pending and Released filters. **New request** is a separate form. Read response is available only after counsellor release; approval alone does not reveal draft content.
- Oversight: **Integrity check** and **Event history** are separate pages. Case admin has **Storage overview** and **Encrypted records**.

Links have distinct bookmarkable hash URLs and support browser Back/Forward. Page navigation warns before discarding unsent text. Browser reload also asks where supported. Unsent text is not automatically saved. Verify opens separately.

Ctrl+R reloads the current page without another password prompt while the tab session is valid. The browser stores the bearer token in sessionStorage and only the current account's nonextractable CryptoKey handle in IndexedDB. No password, raw private-key bytes or decrypted case text is saved. The server revalidates the account/role before showing protected content. Client expiry remains one hour from login, without extension on reload. Logout revokes the token and deletes its local session record. Expired records are pruned on a later visit; closing a tab does not guarantee immediate physical deletion from browser storage. Server restart, missing storage, account mismatch or expired/revoked credentials requires signing in again. Browser session restore/duplicate-tab features may restore tab credentials; log out on shared devices.

Restart the server after updating the session/status handlers, retaining the same database and vault. Do not use `--fresh` to apply these changes. No database/key migration is required.

## Rehearsal

1. Student: the header shows the account’s actual name/ID and role; “Your counsellor” shows the assigned provider even without a case.
2. Counsellor: select an eligible assigned student and write their confidential case note. Case creation does not ask for consent. The student sees “No consent request”.
3. Authority: select the student by name/ID and state the purpose. The app displays and routes to the assigned counsellor. The enrollment directory does not reveal whether a counselling case exists.
4. Assigned counsellor: select the case, choose the Authority request for that exact student, write the minimal response for its purpose, and choose “Ask student for consent”. Different students can have different referrals.
5. Owning student: review the Authority purpose and exact proposed referral. Approve or leave unapproved; revoke before release if needed. The response draft is confidential to the student/counsellor until release; the student is told Authority already knows their identity.
6. Assigned counsellor: review the approved text, confirm privacy, and choose “Release approved referral”. The server rejects skipped steps, wrong proposal IDs and altered approved content.
7. Authority: released responses show the requested student and the request being answered; confidential case details remain inaccessible. Full-case and note access are denied.
8. Case admin inspects ciphertext; Oversight inspects audit. Loopback Verify shows redacted real Fabric commit/endorsement checks without case/note/request IDs, actors, envelopes or tokens.


A released referral cannot be recalled. Authority replies and emergency identity release are outside the demo. One case per student, one referral per case. Counsellor-2 can create only Leena’s case. Student-2 can decrypt only Arjun’s case and notes.

## What the demo does and does not prove

Actual browser AES-256-GCM, fresh per-record keys and RSA-OAEP-SHA256 wrapping; account-derived backend roles; account-only private fixture delivery; encrypted off-chain records; real Fabric chaincode, two required organization endorsements, separate three-peer ledgers and valid committed transaction receipts. A durable prepared snapshot reconciles remote commits with the off-chain cache. Tests cover authorization, consent lifecycle, tampering, rollback/restart and current-store coverage checks.

All credentials are published synthetic fixtures. The local server creates the fixture RSA keys and knows their passwords; it stores password-encrypted private fixtures separately from ciphertext records, mode 0600 outside the web folder. A browser unlocks only its signed-in fixture and imports a nonextractable key; its tab session retains that CryptoKey handle in IndexedDB for reload continuity. This is not zero knowledge or production key management. Anyone knowing another fixture credential can sign in as that account. Administrators can recover fixtures and rewrite both data and audit. There is no real college authentication, production enrollment/assignment administration, independent institutional key custody, zk-SNARK or external anchor. Fabric endorsement is real, but all development organizations and signing fixtures share one host/operator. The browser HTTP demo remains loopback-only. Avoid production/security claims. Use synthetic data only, never student/health information. Normal restart is tested; power-loss durability is not promised.

The current HTTP contract is [HTTP-CONTRACT-v0.6.md](HTTP-CONTRACT-v0.6.md). [SECURITY.md](../SECURITY.md) maps threat scenarios to tests and limitations. Older contracts are retained as history and their role-picker clauses are superseded.

## Tests

```
export CRYPTOCARE_FABRIC_CONFIG="$(pwd)/../network/.state/client.json"
go test -race ./...
go vet ./...
go build -o bin/cryptocare-server ./cmd/cryptocare-server
npm ci
npx playwright install chromium
npm test
npm run test:fabric-faults
```

Browser tests create a temporary loopback server and remove its synthetic data. Screenshots go under evidence/. Backend tests cover the prior policy/storage/audit suite plus account login, throttling, expiry/logout replay, wrong-account key denial, fixture encryption, paired generation binding and no-overwrite restarts. `tests/workspace.mjs` replaces the former combined-page suites and covers the full case/meeting-notes/consent/response/audit/Verify flow with real crypto, separate-tab account isolation and reload decryption, no role switching, mobile layout, nonextractable private keys and tamper rejection.

Usability regression tests additionally cover reachable password controls, failed-login focus, independent crypto helper arguments, unsent-draft navigation, save focus/date retention, separate audit tabs, reduced motion and viewport widths from 320 to 1920 pixels.

Counsellors can edit a response while it is awaiting consent or after consent is revoked. Each sent revision gets a new proposal ID and requires fresh approval. Approved and released responses cannot be edited. Earlier encrypted revisions remain in the audit history. Authority already knows the requested identity; review limits the response to information needed for its purpose rather than requiring anonymity.

Typography is bundled locally: Inter for the interface and Source Code Pro for technical values/code. Font licenses and upstream sources are in `demo/licenses/`. No external font service is required. Response review text is boxed separately from approval actions, and revision actions wrap with consistent gaps on narrow screens.

## Fabric operations

`python3 ../network/manage.py status` shows the actual organization peer heights/hashes. `python3 ../network/manage.py down` stops only this network and retains its ledgers/identity material. `python3 ../network/bootstrap.py` resumes and verifies it. Keep `network/.state/` and the off-chain DB/vault in your backup plan.

Fabric outages are never silently converted to local successes. Protected data/verification returns 503 when peers cannot be verified; unconfirmed writes leave the current snapshot unchanged and may retain a prepared snapshot for reconciliation. Reload after recovery before retrying an uncertain operation. Logout remains available during an outage.

The fault suite interrupts the actual local endorsement/orderer/peer processes and restarts the whole network using its own isolated data namespace; do not run it during a presentation or concurrently with other network tests.
