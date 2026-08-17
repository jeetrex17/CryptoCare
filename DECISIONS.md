# Design decisions

Decisions that shaped the system, with the reasoning that produced them. Each
entry is dated, states what was decided, and — more usefully — states what would
have to change for the decision to be revisited.

Kept because the report and the viva both ask *why*, and reconstructing the
reasoning three months later is guesswork.

---

## D-001 · No zero-knowledge proofs in this system

**Date:** 2026-08-17
**Status:** Accepted
**Supersedes:** the earlier plan for a gnark/Groth16 anonymous-referral circuit

### Decision

The system uses no zero-knowledge proofs. Identity privacy comes from private
data collections, pseudonymous case IDs, and endorsement policies. `ZK.md`,
which specified a Merkle-membership circuit with nullifiers, is removed.

### Why

The design assumes **the counsellor knows the student.** That is not a
limitation to engineer around — it is how counselling works, and breaking it
would make the system worse. But it removes the party a zero-knowledge proof
would have been protecting against.

Every property the circuit was going to provide is already provided, more
simply, by something else:

| The proof would have shown | Already provided by | Verdict |
|---|---|---|
| Student is genuinely enrolled, without revealing which student | College login, plus a counsellor who knows them | The verifier is told the identity through another channel; the proof adds nothing |
| Dean learns `dept` but not the name | Pseudonymous case ID + `col_referral` collection | Solved without cryptography |
| The disclosed attribute is provably the registrar's value | — | Real, but defends against a counsellor lying about a department. Nobody has claimed that threat |
| Referrals unlinkable across cases | Random per-case IDs | Solved |

A zero-knowledge proof earns its place when **no trusted party already knows the
identity.** This design has one, by intent. Building the circuit anyway would
have produced a component that is impressive to describe and load-bearing for
nothing — and a reviewer who works out that it protects against no one in the
threat model is a worse outcome than not having it.

### Costs we accept

**The research contribution narrows.** What remains is an applied-systems
result: an audit gate that cannot be bypassed by the organisation it constrains,
built on a Fabric limitation (key-level endorsement cannot protect key creation)
and the cross-chaincode namespace mechanism that works around it. That is a
genuine finding, and it is narrower than "we built a ZK system."

**The original brief is not fully answered.** The brief says students are
discouraged from seeking help because their identity may be disclosed. This
system protects a student from the *Dean*. It does not protect them from the
counsellor, so a student who fears exposure still has to sit in front of someone
who learns exactly who they are. **State this plainly in the report** as a scope
boundary, not a solved problem.

### What would reverse this decision

Adding an **anonymous intake channel** — a student files a disclosure and
*nobody*, counsellor included, learns who they are, while the system still
guarantees they are a real enrolled student. No access-control mechanism can do
that; it needs a proof of membership, and a nullifier to stop one person filing
fifty reports.

That is the condition under which zero-knowledge stops being decoration. It is
also a different product: you cannot do follow-up care or crisis intervention
with someone you cannot contact, so it works as a triage and disclosure channel
(harassment reports, first contact), not as a replacement for counselling.

Recorded as future work. The removed circuit design is recoverable from git
history if it is ever picked up.

### Note on the repository name

The repo is `zk-counsel`, which no longer describes what is built. Renaming is
cheap now and gets expensive once the name is in a report, a submission, or a
citation. Worth settling before the next milestone.

---

## Template for new entries

```
## D-00N · <decision in one line>

**Date:**
**Status:** Proposed | Accepted | Superseded by D-00X

### Decision
### Why
### Costs we accept
### What would reverse this decision
```
