# Mentor presentation

All names, situations and notes in this dataset are fictional. This local network
uses published test passwords; it is not connected to college accounts.

From `demo`, run:

```bash
python3 run.py --presentation
```

Open [CryptoCare](http://localhost:8080). The first launch creates and verifies
12 encrypted cases, 36 dated meeting notes, and referrals at different stages.
Later launches resume the same saved records; they do not reset your changes.
Stop the existing server with Ctrl+C before starting another one on port 8080.
Node.js 22+ and Go are required; the launcher provisions the local Fabric network.

The database, its matching key vault, and completion manifest are saved in
`demo/data/presentation/` (ignored by Git). Keep the database and key vault together.
Do not use `--fresh` to resume this dataset.

## Accounts and demonstrations

| Username | Password | Name | Counsellor | Starting sharing state |
|---|---|---|---|---|
| student | demo-student-01 | Maya Raman · STU-1042 | Dr. Asha Mehta | Released |
| student-2 | demo-student-02 | Arjun Shah · STU-1043 | Dr. Asha Mehta | Awaiting consent |
| student-3 | demo-student-03 | Leena Rao · STU-1044 | Dr. Rohan Desai | Approved, awaiting release |
| student-4 | demo-student-04 | Aarav Menon · STU-1045 | Dr. Asha Mehta | Private, no referral |
| student-5 | demo-student-05 | Isha Patel · STU-1046 | Dr. Rohan Desai | Released |
| student-6 | demo-student-06 | Kabir Sethi · STU-1047 | Dr. Rohan Desai | Consent revoked, unreleased |
| student-7 | demo-student-07 | Ananya Bose · STU-1048 | Dr. Nisha Kapoor | Awaiting consent |
| student-8 | demo-student-08 | Rohan Nair · STU-1049 | Dr. Nisha Kapoor | Private, no referral |
| student-9 | demo-student-09 | Meera Joshi · STU-1050 | Dr. Nisha Kapoor | Approved, awaiting release |
| student-10 | demo-student-10 | Dev Malhotra · STU-1051 | Dr. Vikram Sen | Released |
| student-11 | demo-student-11 | Sara Khan · STU-1052 | Dr. Vikram Sen | Awaiting consent |
| student-12 | demo-student-12 | Neel Deshmukh · STU-1053 | Dr. Vikram Sen | Private, no referral |

| Username | Password | Role / name |
|---|---|---|
| counsellor | demo-counsellor-01 | Dr. Asha Mehta |
| counsellor-2 | demo-counsellor-02 | Dr. Rohan Desai |
| counsellor-3 | demo-counsellor-03 | Dr. Nisha Kapoor |
| counsellor-4 | demo-counsellor-04 | Dr. Vikram Sen |
| authority | demo-authority-01 | Academic Support Office |
| oversight | demo-oversight-01 | Audit reviewer |
| case-admin | demo-admin-01 | Encrypted storage operator |

1. Sign in as `counsellor`. Show the three assigned students, case overview and dated meeting notes.
2. Open Arjun's Sharing page to show the exact response awaiting consent. Sign out.
3. Sign in as `student-2`. Show the assigned counsellor and approve the referral on Sharing requests.
4. Sign back in as `counsellor`, review the approved text and release it.
5. Sign in as `authority`. Show that the released referral is readable without the student's identity or confidential notes.
6. Use `student-6` to demonstrate revoked consent, and `counsellor-3` to show a separate assigned roster.
7. Use Verify ledger to show real committed Fabric evidence. No plaintext case content is written to Fabric.

Use separate browser profiles for simultaneous accounts, or sign out before switching.
The initial distribution is 3 private cases, 3 awaiting consent, 2 approved,
3 released and 1 revoked. Seeding performs real logins, encryption, student
approvals and releases through the existing API, rather than bypassing permissions.

Presentation accounts are enabled only by `--presentation`; ordinary runs keep
the smaller original roster. Existing databases and network history are not reset.
Historical Fabric commitments remain on the append-only ledger even if an old
local database and its decryption keys are deleted.
