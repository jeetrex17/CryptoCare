# CryptoCare security boundaries and validation

Scope: the runnable Fabric-backed local development application in `demo/`, [HTTP contract v0.7](demo/HTTP-CONTRACT-v0.7.md). Fabric 2.5.16 is actually running; the old local hash chain is retained only for legacy migration checks/reference unit fixtures. No claim is made that tests prove the absence of every vulnerability.

## Assets and trust

Protected assets include counselling/meeting content, record ownership, the exact approved response, per-account encryption keys, Fabric client signing keys and consistency of off-chain ciphertext with committed ledger state.

The browser performs AES-GCM encryption and per-account RSA wrapping. The API authenticates published synthetic accounts and holds a **custodial development Fabric wallet** with an X.509 signing identity per fixture account. Chaincode derives its actor from the verified MSP/certificate, rather than a caller's role field. Fixed enrollment/assignment fixtures are trusted by both the app and chaincode. This is not real college authentication, student-held blockchain signing, account activation, certificate lifecycle administration, HSM custody or personal nonrepudiation.

Fabric's CareMSP and OversightMSP peers must both endorse a workflow change. AdministrationMSP maintains a third ledger. The API compares committed state/receipts across all three peers. All peers, the Raft orderer and their three chaincode services are separate real processes, but **one host/operator controls all organizations, CAs and fixture credentials**. This is a development topology, not independent production governance or high availability.

Client/peer and ordering connections use TLS. Receipt validation checks committed transaction validity, block data hashes, enrollment certificate trust, endorsement signatures and required MSPs. External chaincode transport is unencrypted only on loopback, as permitted for a simple development setup; production deployment needs independently secured chaincode transport and organizational administration.

## Invariant-to-test map

| Threat | Enforced boundary | Evidence |
|---|---|---|
| HTTP role/account spoofing | Credentials derive the account/role; bodies cannot override it; expiry/revocation deny replay | Existing account/session/ownership Go suites and `workspace.mjs` |
| Chaincode role spoofing / bypassing HTTP | Signed MSP/X.509 identity maps to fixed application actor; chaincode checks role, ownership and assignment independently | `TestRealFabricWorkflowAndEndorsements` invokes Fabric directly with wrong account identities |
| Counsellor reads/writes another counsellor's student | HTTP case/key boundaries plus on-chain ownership checks | `TestAccountOwnershipAcrossAllCaseRoutes`, `TestEligibleStudentAndPerAccountKeys`, real multi-account browser flow |
| Wrong student under the same counsellor | Counsellor draft and owning student approval bind the exact case/current proposal | `TestSameCounsellorStudentsCannotApproveEachOthersDraft`, real Gateway wrong-student tests |
| Unsolicited/automatic consent | Case creation does not grant consent; counsellor must draft, owning student must approve | `TestReferralStagesCannotBeSkipped`, browser empty-sharing and explicit-approval checks |
| Stale/replaced or edited approved draft | Fresh immutable proposal identity, compare-and-swap replacement and approval lock | `TestDraftRevisionRequiresFreshConsentAndKeepsHistory`, real Gateway stale/edit tests and browser revision flow |
| Altered release / revoked approval | Chaincode atomically compares current approved hash and proposal before release; delivery locks further revocation | Real Gateway altered-release/revocation tests, Go store race/ownership suites and browser exact release |
| Concurrent transactions | Expected state version plus real Fabric MVCC; only the committed projection installs locally | `TestRealFabricWorkflowAndEndorsements` submits two real conflicting writes and verifies one success |
| Required endorsement unavailable | No local success; mutation fails 503, unsent text remains | `fabric-faults.mjs` stops the actual Oversight chaincode service |
| Orderer unavailable / commit uncertain | Prepared snapshot precedes submission; no install without valid commit and matching peers; reconcile before retry | Real orderer-outage test, `TestRealFabricPreparedRecoveryAndTamperRefusal` |
| Peer unavailable / stale proof | Protected reads and public verification require peer agreement; no cached verification success fallback | Real peer-outage test; Verify UI in-flight/network/malformed-state suite |
| Crash after remote commit | Matching durable preparation rolls forward after restart; uncommitted preparation cannot install | `TestRealFabricPreparedRecoveryAndTamperRefusal` uses actual Fabric commits |
| Changed off-chain JSON | Complete snapshot and individual record/ownership commitments must match Fabric; persisted file re-read on verification | Real off-chain tamper-refusal test and browser encrypted-record checks |
| History/endorsement forgery | Actual Fabric key history, tx validity bitmap, block data/header hashes and trusted endorsement signatures are inspected across peers | Real Gateway receipt assertions; three-peer height/hash agreement |
| Legacy history misrepresented as Fabric | Explicit validated migration checkpoint; no fabricated historical Fabric actions | Real checkpoint/recovery test; migration flag required for populated data |
| Full case / notes / pending draft disclosed to Authority | Role/ownership/key endpoints deny access; only released random references and approved envelopes are exposed | Existing Go authorization/key suites, `TestCounsellorStartsReferralAndAuthorityNeverReceivesStudentIdentity`, real browser decryption/denial tests |
| Public Verify leaks identity/content | Explicit redacted DTO includes only event/time/block/transaction/MSP metadata, not case/note/request IDs, application actor refs, ciphertext hashes or envelopes | Go public DTO/reference tests and real browser public redaction assertion |
| At-rest/on-wire application plaintext leak | Fresh AES-GCM record keys and per-account RSA-OAEP recipients; no plaintext dates/content in journal or Fabric command fields | Real browser encryption/tamper/recipient tests; typed hash-only chaincode commands |
| Key fixture exposed to another account | Own-account private fixture endpoint; no admin/Authority full-case key; nonextractable browser import | Existing key-boundary/restart tests and real browser crypto checks |
| Reload cache impersonation | Server revalidates token/account/role; only current nonextractable key cached; logout deletes/revokes; expiry/mismatch/restart fail closed | Real browser session/cache tests |
| Hostile web origin / injected UI text | Loopback host/origin restrictions, bearer tokens, CSP/anti-framing, escaped output and exact static asset allowlist | `TestLocalOriginAndSecurityHeaders` and browser flows with real headers |
| Full network restart loses data | Normal down/up retains ledger/MSP material and transaction identities | Real native network restart fault test |

Reference Go tests explicitly instantiate the old local store to validate historical records and established policy cases. They are not evidence that a Fabric network ran. Real integration tests explicitly skip without `CRYPTOCARE_FABRIC_CONFIG`; the documented validation command supplies it and does not substitute mocks.

## Deliberate permissions and remaining limits

- **Referral identity boundary:** Authority cannot enumerate students, initiate requests, inspect pending statuses, or obtain student identity metadata with released referrals. `TestAuthorityCannotRequestOrEnumerateStudents` verifies retired routes; the anonymous-release tests inspect actual API payloads as well as UI output. Historical identity disclosures cannot be recalled, and historic records are not rewritten.
- **Content review:** Common names, student-number patterns, email addresses and phone numbers are blocked by the normal browser before encryption; student approval repeats the guard. This is a usability safeguard, not a cryptographic or server-side guarantee. A modified client can bypass it, and indirect identifying details require human review. Encryption prevents the server/chaincode from checking the meaning of the text.
- **Raw Fabric access:** Application-level identity confidentiality does not hide ownership from a host operator or organization administrator with raw ledgers, certificates and the fixture registry. Opaque references are linkable to those administrators. No zero-knowledge anonymity or protection against colluding organizations is claimed.
- **Authorized disclosure:** Student/counsellor readers can copy plaintext. The server/chaincode cannot prove the semantic correctness of encrypted text or RSA wrapping. Human purpose/minimization review remains necessary. No emergency identity-release override or Authority reply workflow is implemented.
- **Ledger metadata:** Organization peers see opaque ownership relationships, random record IDs, sizes, version counters and transaction timing. Public loopback Verify exposes redacted activity timing/counts. No traffic-analysis protection or zero-knowledge protocol is claimed.
- **Host custody:** The operator knows fixture passwords and can obtain all development signing/encryption fixtures. Nonextractable keys and Fabric cannot protect against compromised hosts, extensions, same-origin code execution or an operator controlling all organizations. Independent governance requires genuinely separate administrators and protected identity/key custody.
- **Local availability:** One orderer is a single point of failure; the app deliberately requires three-peer verification for protected reads. The external encrypted snapshot/vault remains necessary for content availability. Fabric stores commitments, not a backup of the encrypted records. Back up both off-chain data and `network/.state/`.
- **Migration trust:** Local history checks establish self-consistency, not independent truth. An authorized migration administrator can import a checkpoint; its earlier actions are not retroactively Fabric-endorsed.
- **Browser reload persistence:** Tab sessionStorage holds the bearer token/reference; IndexedDB retains the active account's nonextractable CryptoKey. No passwords/raw key bytes/plaintext records are stored. Expired records are pruned on subsequent access; tab closure does not promise immediate physical deletion. Browser duplicate/restore behavior may restore a tab session. Log out on shared devices.
- **Durability:** Prepared snapshots are fsynced before submission/installation and commit recovery is tested. This is not a promise of survival under every disk, power-loss, operating-system or malicious administrator failure.

## Run validation

```sh
python3 network/bootstrap.py
export CRYPTOCARE_FABRIC_CONFIG="$PWD/network/.state/client.json"
cd demo
go test -race ./...
go vet ./...
PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/usr/bin/chromium npm test
npm run test:fabric-faults
```

The fault suite stops only identity-checked processes recorded in this project's development manifest, uses its own temporary database, restores the network, and retains its ledger files. Run it separately from other network tests and live presentations. No real student data is required or appropriate.
