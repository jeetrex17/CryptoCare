# Hyperledger Fabric in CryptoCare

The runnable application now uses **real Hyperledger Fabric 2.5.16** for workflow state and audit commitments. The web service refuses to start without its Fabric configuration. There is no runtime JSON-ledger fallback.

The local setup runs the official Fabric binaries directly, without Docker or root privileges. It is a development network, not a production institutional deployment.

## Actual network

| Component | Local endpoint | Responsibility |
|---|---|---|
| CareMSP peer | TLS `127.0.0.1:7051` | Counselling/student workflow endorsement and ledger |
| AdministrationMSP peer | TLS `127.0.0.1:8051` | Administrative organization ledger |
| OversightMSP peer | TLS `127.0.0.1:9051` | Required oversight endorsement and ledger |
| Raft orderer | TLS `127.0.0.1:7050` | Ordering and channel blocks |
| Orderer admin | mutual TLS `127.0.0.1:7053` | Channel participation |
| External chaincode services | loopback `9991`, `9992`, `9993` | One process per organization |

Channel: `cryptocare`. Chaincode: `cryptocare`, lifecycle version `2.0` (sequence `2` when upgrading the existing v1 network, sequence `1` on a fresh network). The committed endorsement policy is **AND(CareMSP.peer, OversightMSP.peer)**. All three organizations approve the chaincode definition. Each peer has a separate ledger directory and external chaincode process.

The external chaincode connection is unencrypted **only on loopback** in this simple development setup. Client-to-peer and orderer connections use TLS. Deployment scripts and generated identity material stay local. All organizations share one machine/operator; their organizational independence is simulated operationally, even though their Fabric processes, certificates, endorsements and blocks are real.

## Data placement

```mermaid
flowchart LR
  Browser[Browser WebCrypto] --> API[Go API / Fabric Gateway]
  API --> Cache[(Off-chain encrypted snapshot)]
  API --> Care[Care peer]
  API --> Over[Oversight peer]
  Care --> Orderer[Raft orderer]
  Over --> Orderer
  Orderer --> Care
  Orderer --> Admin[Administration peer]
  Orderer --> Over
```

Fabric stores random record IDs, opaque account references, ownership/assignment commitments, encrypted-content hashes, proposal identities, current approvals, released-content hashes, snapshot commitments and transaction history. **Normal application transactions never send student names/numbers, purpose text, case/meeting/response content, passwords or encryption keys to Fabric.**

The existing encrypted JSON snapshot and its paired RSA fixture vault stay off-chain. The API compares the snapshot's canonical commitment and its individual record/ownership projection with committed state on all three peers before serving protected data. Editing the JSON file cannot grant consent or change ownership.

## Independently enforced policy

`demo/internal/fabriccontract` is deployed chaincode. It derives the application actor from the transaction's verified X.509 MSP identity, not a role field supplied in a command. `demo/internal/fabricmodel` implements its deterministic state transitions:

- A counsellor creates cases and notes only for their assigned students.
- Authority cannot create new student-targeted requests.
- Only the assigned counsellor can initiate a draft for their case; no Authority request is attached.
- Only the owning student's Fabric identity can approve/revoke the current proposal.
- A pending/revoked draft may be revised with a fresh proposal ID and the current replacement ID. Approval blocks edits; release blocks further revocation/revision. Older identity-based pending drafts require revocation/reissue and fresh consent; historical releases remain readable.
- A counsellor releases only the exact current approved encrypted-content hash.
- Expected ledger versions and Fabric MVCC prevent stale/concurrent state updates from both committing.

Published demo logins map to fixed development Fabric identities. The API holds their signing keys in a **custodial fixture wallet**. This is not student-held blockchain signing, real college identity provisioning, HSM custody or a nonrepudiation claim. A host operator can impersonate fixture users. College account activation and personal identity custody remain separate work.

## Commit and recovery

1. Validate the request and compute its authorized transition.
2. Write a mode-0600 prepared encrypted snapshot beside the current database.
3. Submit a real Gateway transaction and wait for valid commit.
4. Compare the resulting state across all three organization peers.
5. Install the prepared snapshot only if its complete projection matches the committed state.

A lost response does not mean success or failure is assumed. An unresolved preparation remains available for reconciliation. After restart, committed preparations roll forward; uncommitted ones cannot replace the current snapshot. A peer/endorsement/ordering failure never becomes a local-only success. Confirmed old reads can remain available during an orderer outage; unconfirmed writes fail.

## Existing data

Use the existing database **and matching vault**, with an explicit one-time `--migrate-to-fabric`. Migration first checks the legacy journal's local self-consistency. It then commits a **migration checkpoint** of current commitments. Earlier local history is retained off-chain and is **not represented as historically endorsed Fabric transactions**. Existing ciphertext and decryption keys are preserved.

Keep the Fabric ledgers and identity material in `network/.state/` together with the off-chain database/vault. Losing/resetting the Fabric network is not a normal restart and cannot be silently replaced with an empty ledger.

## Run and verify

From the repository:

```sh
python3 network/bootstrap.py
cd demo
python3 run.py --db /path/to/existing/db.json --migrate-to-fabric
```

For subsequent runs omit `--migrate-to-fabric`. A new isolated dataset can use `python3 run.py --fresh`. Fresh creates a new database namespace; it does not delete older files or reset the network.

```sh
python3 network/manage.py status
python3 network/manage.py down   # stops only this network; retains ledgers/keys
python3 network/bootstrap.py     # resumes the same network
```

The audit and Verify pages read actual Fabric history. Commit proofs include transaction IDs, block numbers/hashes, validity codes and required endorsement organizations. The Gateway checks block data hashes and endorsement signatures against the configured enrollment roots, and compares receipts across all three peers. Public loopback output redacts case/note IDs, application actor references and content commitments.

## Validation

```sh
export CRYPTOCARE_FABRIC_CONFIG="$PWD/network/.state/client.json"
cd demo
go test -race ./...
go vet ./...
PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/usr/bin/chromium npm test
npm run test:fabric-faults
```

Go integration tests skip explicitly when the Fabric configuration is absent; they do not substitute mocks for a network. With the configuration set they submit real transactions and verify actual blocks/endorsements. The fault suite temporarily stops this development network's own services and must be run separately from other network tests or a live presentation.

See [SECURITY.md](SECURITY.md) and [current HTTP contract](demo/HTTP-CONTRACT-v0.7.md) for boundaries and limitations.

Primary references: [Fabric installation](https://hyperledger-fabric.readthedocs.io/en/release-2.5/install.html), [external chaincode service](https://hyperledger-fabric.readthedocs.io/en/release-2.5/cc_service.html), [channel participation](https://hyperledger-fabric.readthedocs.io/en/release-2.5/create_channel/create_channel_participation.html), [Gateway application flow](https://hyperledger-fabric.readthedocs.io/en/release-2.5/write_first_app.html).

## Referral privacy

Authority’s application view contains released random references and approved encrypted referrals only. Its roster/request endpoints are retired (410); neither pending status nor identity metadata is returned. The browser flags common names/IDs/contact details before encryption, and both counsellor and student review the exact text. This is not a proof of semantic anonymization: the server cannot inspect encrypted content, a modified client can bypass the wording guard, contextual details may identify someone, and an operator with raw organization ledgers/fixture mappings can associate opaque references. Fabric organization administrators are outside this application-level identity-confidentiality boundary.

The deploy script queries the actual committed definition and performs a Fabric lifecycle upgrade while retaining state/history and the same endorsement policy. It never resets the channel to apply a workflow change.
