# CryptoCare

A working local demonstration of consent-controlled college counselling information sharing, backed by **Hyperledger Fabric 2.5.16**.

The assigned counsellor initiates a support referral without identifying the student. The student reviews the exact draft and chooses whether to approve it; only then can the counsellor release it to Authority. Authority receives a random reference and the approved encrypted referral, with no student roster, student identity metadata or access to pending drafts, full cases or meeting notes.

## Run

Requires Linux amd64, Python 3, Go 1.26.6+ and internet access for the initial pinned Fabric/Go dependency downloads. Docker and root privileges are not required.

```sh
cd demo
python3 run.py
```

Open [CryptoCare](http://localhost:8080), using [published synthetic accounts](demo/DEMO-CREDENTIALS.md) and fictional data only. First start downloads verified official Fabric binaries, builds the chaincode/application and starts three organization peers, their chaincode services and a Raft orderer. Later starts retain their ledgers and identities.

To retain an existing compatible database and its matching `.keys.json` vault, use an explicit one-time migration:

```sh
python3 run.py --db /path/to/your/db.json --migrate-to-fabric
```

Subsequent starts use the same `--db` command without `--migrate-to-fabric`. Existing ciphertext and RSA keys are preserved. Migration commits a current-state checkpoint; old local events are not falsely presented as historical Fabric transactions. Back up the database/vault and `network/.state/`.

`--fresh` creates a separate temporary database namespace. It does not delete old cases or reset Fabric. Never use it merely to apply code changes.

## Actual implementation

| Component | Role |
|---|---|
| Browser WebCrypto | AES-256-GCM encryption, per-account RSA-OAEP key wrapping, exact draft review |
| Go API and off-chain snapshot | Login/ownership checks and encrypted records; no JSON-only ledger fallback |
| Fabric chaincode | Independent MSP-identity/assignment checks, proposal/consent/revocation/release rules and MVCC |
| Three organization peers | CareMSP, AdministrationMSP, OversightMSP; separate ledgers/processes |
| Required endorsement | CareMSP **and** OversightMSP peer signatures |
| Fabric audit | Real transaction IDs, block hashes/validity and verified endorsements |

Names, student numbers, purpose text, counselling content, passwords and encryption keys are not sent to Fabric by the normal application. Fabric records random IDs, opaque account references and commitments. A peer/endorsement/ordering failure never becomes a local success. Interrupted commits are reconciled from a durable prepared snapshot.

Each role has separate task pages. Students have case, meeting-note and sharing-approval pages; counsellors have an assigned-case directory and case sections; Authority has a released-referral inbox with no enrollment directory or request-creation flow. Ctrl+R retains a server-verified tab session and current page until expiry. Passwords and decrypted records are not cached.

## Test

From the repository root:

```sh
python3 network/bootstrap.py
export CRYPTOCARE_FABRIC_CONFIG="$PWD/network/.state/client.json"
cd demo
go test -race ./...
go vet ./...
npm ci
PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/usr/bin/chromium npm test
npm run test:fabric-faults
```

Use `npx playwright install chromium` and omit the executable-path override if using Playwright's bundled browser. Real Go integration tests require the configuration above; without it they explicitly skip rather than simulate Fabric. The fault suite temporarily interrupts only this development network and should not run during a presentation or concurrently with other network tests.

## Limits

The network runs on one host with one operator and a single Raft orderer. Logical organizations and signatures are real, but independent institutional administration is not. Published fixture passwords and a server-held development Fabric signing wallet are not real college identity provisioning or personal student key custody. Nonextractable browser keys do not protect against a compromised host/browser or authorized readers copying plaintext. Use fictional data only.

## Documentation

- [Actual Fabric architecture and startup](HYPERLEDGER.md)
- [Current HTTP contract v0.7](demo/HTTP-CONTRACT-v0.7.md)
- [Security assumptions and threat tests](SECURITY.md)
- [Presenter guide](demo/DEMO.md)
- [Synthetic accounts](demo/DEMO-CREDENTIALS.md)

Older architecture/anonymous-referral/ZK documents are historical or proposed designs; the runnable contract above is authoritative. Fabric does not implement zk-SNARKs, automatic emergency disclosure, real enrollment administration or production key recovery.
