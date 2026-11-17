# Threat model and validation

Scope: the runnable local synthetic demo in `demo/`, contract [v0.5](demo/HTTP-CONTRACT-v0.5.md). Design documents describe a larger target; Fabric, college authentication, independent keys and real deployment are not implemented. Use fictional data. There is no claim that testing proves the absence of every possible vulnerability.

## Assets, actors, and trust boundaries

Protected assets are case content, session-note dates/text, student/counsellor ownership, response consent and approved content, account keys/tokens, and audit consistency. Three student accounts and two counsellor accounts exercise horizontal separation; Authority, case-admin and oversight exercise different privileges. Authority is allowed to know enrollment identity and assignment and to request information about a specific student; this is content confidentiality, not identity anonymity. Roles alone never grant participant case access.

The API trusts its fixed enrollment/assignment registry and authenticated account identity. It treats browser IDs, role claims, envelopes, consent changes, and HTTP inputs as untrusted. The browser uses WebCrypto and imports only its own private RSA key as nonextractable. The server provisions published password-encrypted fixture keys, so the operator remains trusted for key custody and served JavaScript. The local disk journal commits records and audit together. There is no independent auditor/anchor outside the server’s control.

## Threat-to-evidence matrix

| Category / threat | Enforced behavior | Validation evidence |
|---|---|---|
| Spoofing / role or account override | Server derives account and role from credentials; revoked/expired tokens fail; no role-picker minting | `TestAccountKeyBoundaryAndRestart`, session expiry/revocation tests, browser logout/reload checks |
| Elevation / counsellor reads another counsellor’s student | Every case, notes, preview, release and case-list operation checks account ownership and assignment | `TestAccountOwnershipAcrossAllCaseRoutes`, `TestEligibleStudentAndPerAccountKeys`, `tests/workspace.mjs` |
| Disclosure / student reads or consents for another student | Owner account required, even for another account with the same role; unrelated cases return 404 | `TestAccountOwnershipAcrossAllCaseRoutes`, multi-account browser decryption and note checks |
| Tampering / forged enrollment, wrong recipient, duplicate case | Only eligible assigned students can be selected; counselor is server-derived; exact account recipient sets; uniqueness checked inside the mutation | Eligible-student tests, malformed-envelope tests, concurrent duplicate tests |
| Workflow bypass / automatic or unsolicited consent | Cases have no prompt by default; Authority must initiate, the assigned counsellor must explicitly draft, and the student must approve the current proposal | `TestReferralStagesCannotBeSkipped`, `TestConsentDraftTamperAndRestart`, multi-account browser no-request and distinct-text assertions |
| Student targeting / one counsellor chooses the wrong student | Requests bind the exact enrolled student; assigned counsellor is server-derived; same-counsellor cross-student draft reuse is rejected | `TestAuthorityTargetsEnrolledStudentAndServerDerivesCounsellor`, `TestSameCounsellorCannotUseRequestForAnotherStudent`, `tests/workspace.mjs` |
| Upgrade / general request gains new identity or consent | Obsolete general drafts require targeted reissue and fresh consent; archived commitments remain verifiable; old completed releases do not gain identity metadata | `TestLegacyGenericDraftRequiresTargetedReissueWithoutLosingHistory`, `TestHistoricalGenericReleaseIsNotRetroactivelyIdentified` |
| Tampering / counselor substitutes a request after approval | Student commits exact encrypted envelope; release compares bytes atomically; counselor decrypts and reviews it | Ownership-route tests, `TestConsentCannotBeReplacedAfterRelease`, multi-account browser approval/revoke/reapprove/release |
| Race / consent revoked during release | Revoke, envelope comparison and referral release serialize under one store lock; released consent is immutable | `TestConcurrentConsentReferralRace` runs 50 owned-case trials under Go race detector |
| Disclosure / Authority accesses full case, notes or unapproved draft | Authority may read basic enrollment identity and its targeted requests; only released approved responses expose case linkage. Full-case/note/preview and content-key access remain denied | Go role/ownership/key suites, `tests/workspace.mjs` |
| Disclosure / shared role key exposes another student | Separate RSA pair and password-encrypted fixture per account; own-key endpoint and public directory scoped; nonextractable browser private keys | `TestEligibleStudentAndPerAccountKeys`, key-boundary/restart tests, real multi-account browser encryption/decryption |
| Tampering / edited, deleted, orphaned or transplanted record | Hash-chain and bidirectional coverage checks bind type and case/note ID; current consent commitments also checked | Audit tamper/truncation/deletion tests, `TestApprovedReferralTamperingIsDetected`, browser AES-GCM tamper rejection |
| Tampering / consent flag diverges from latest consent event | Current flag must agree with latest grant/revoke; active approved envelope must match grant hash; released envelope must match approval | Consent-history tamper regression tests and global/scoped audit coverage checks |
| Reliability / failed write or restart changes permissions or keys | Mutation rollback; paired generation/key binding; no silent key replacement; account ownership persists | Store rollback/restart suite, key-vault suite, ownership restart test, browser server restart |
| Input ambiguity / request smuggling between JSON interpretations | Duplicate names, trailing documents and excessive nesting rejected; exact envelope schema and crypto lengths | `TestMalformedEnvelopeAndAmbiguousJSON` and existing body-size/recipient tests |
| Web attacks / hostile-site access, framing or injected markup | Loopback host/origin checks, no permissive CORS, bearer authorization, CSP, anti-framing and escaped UI text | `TestLocalOriginAndSecurityHeaders`; browser flows run with these headers |
| Disclosure / key files, logs or public Verify reveal content | Asset allowlist, vault outside web root with 0600 mode; explicit redacted public DTOs; no body/token logging | Existing traversal/vault/public redaction tests, browser persisted-plaintext/log checks, `tests/ledger.mjs` |
| Denial of service / large or slow requests | 200 KiB body limit, login failure throttling, HTTP header/body/idle timeouts | Body-size/login-throttle tests; configured executable HTTP limits inspected; no load-test or distributed DoS claim |
| Repudiation / missing action history | Successful mutations append audit events in the same commit; counsellor views scoped, oversight global | Store/audit tests and multi-case browser audit. Events identify role/case, not independently signed individuals; cryptographic nonrepudiation remains unimplemented. |

## Residual risks and explicit exclusions

- **Published accounts:** anyone knowing another fixture password can sign in as it. The demo does not authenticate real people, provide account enrollment/recovery, or administer assignments. This is intentional test data, not a production authentication design.
- **Trusted host and server:** the operator knows fixture passwords and controls JavaScript, data and audit. They can recover keys, change content and rewrite both records and chain. Local hashes are not tamper-proof history or independent verification. Tokens and nonextractable keys cannot protect against a compromised browser, malicious extension, XSS with code execution, debugger or host administrator.
- **Metadata:** the server knows account ownership and a fixed synthetic roster. Envelope recipient account IDs, timestamps, sizes and event counts can reveal relationships/activity. Local unauthenticated Verify exposes redacted timing/counts. Counsellor-scoped audit may expose opaque neighboring chain hashes, not the neighboring cases’ IDs/content. No traffic-analysis or institutional anonymity claim is made.
- **Authorized disclosure and inference:** the assigned counsellor knows the student. Readers can copy plaintext. A modified authorized client may encrypt identifying or unusable content; structural validation cannot prove semantic data minimization or correct RSA wrapping. The normal flow uses a counselor-authored, case-specific draft, student review, and counselor decryption/review. Administrative Authority requests intentionally include the selected student reference and purpose. These are server-visible; they do not authorize access to counselling records. Emergency disclosure and Authority replies are outside this executable; there is no override shortcut.
- **Persistence and availability:** normal restart and write-error rollback are tested. The single-process JSON journal has no database transactions across hosts, process lock, fsync-based crash guarantee, backup/retention system or disaster recovery. Do not run two writers on one journal. Resource exhaustion, malicious authorized flooding, distributed abuse and multi-device credential theft are not solved by demo throttling.
- **Production:** no TLS service, institutional identity, managed device policy, hardened/independent key custody, key rotation/revocation/recovery, external audit anchoring, signed actor attestations, Fabric network, regulatory review or real-student deployment has been delivered. These require a separate deployment design and review.

## Reproduce validation

```sh
cd demo
go test -race ./...
go vet ./...
go build -o bin/cryptocare-server ./cmd/cryptocare-server
npm ci
npx playwright install chromium
npm test
```

For an existing compatible Chromium installation, set `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/path/to/chromium` for `npm test`. Backend fixtures test policy and byte validation; browser tests use actual AES-GCM/RSA-OAEP and a real Go server. Passing these checks supports the listed invariants under the stated assumptions, not universal security certification.

Draft revision checks: `TestDraftRevisionRequiresFreshConsentAndKeepsHistory` covers wrong-account edits, stale proposal approval/editing, immutable proposal identities, approved/released locks, revocation, restart and audit history. Browser `workspace.mjs` exercises pending and revoked editing, fresh approval and named student responses.

## Reload continuity and status metadata

The browser now retains only the active account's nonextractable CryptoKey handle in an IndexedDB session record. The bearer token and random record reference are in tab sessionStorage. Passwords, exportable key bytes and decrypted records are never cached. Before rendering after reload, `/api/session` revalidates the token and its account/role against the key record. Client expiry is fixed at one hour from login; backend expiry/revocation still controls API access. Logout awaits local deletion and server revocation. Expired records are pruned on later use; tab closure does not guarantee immediate disk deletion, and browser duplicate/restore features may restore a tab session. This trades longer local key availability for reload continuity; nonextractability does not protect against same-origin code execution, extensions or host compromise.

Authority can now read explicit request lifecycle status (with counsellor, awaiting student consent, approved awaiting release, released). This is an intentional metadata permission. It does not expose pending text, proposal IDs, consent envelopes or a case association before release. `TestAuthorityRequestProgressDoesNotExposePendingContent` covers that boundary and revocation rollback.

`tests/workspace.mjs` replaces the old combined-page browser suites and verifies role navigation, account isolation, encrypted notes and exact consent/release, key nonextractability, cache account mismatch, tab isolation, logout deletion/revocation, expiry and restart invalidation, protected unsent navigation and responsive pages. `tests/ledger.mjs` retains the separate audit negative-state/keyboard suite.
