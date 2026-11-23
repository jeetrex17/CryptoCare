# Demo credentials (synthetic, published)

These are test accounts, not secrets or college authentication. Each student and counsellor has a distinct RSA key pair even when accounts share a role.

| Username | Password | Role / assignment |
|---|---|---|
| student | demo-student-01 | Maya Raman, STU-1042; assigned to counsellor |
| student-2 | demo-student-02 | Arjun Shah, STU-1043; assigned to counsellor |
| student-3 | demo-student-03 | Leena Rao, STU-1044; assigned to counsellor-2 |
| counsellor | demo-counsellor-01 | Dr. Asha Mehta; Maya and Arjun only |
| counsellor-2 | demo-counsellor-02 | Dr. Rohan Desai; Leena only |
| authority | demo-authority-01 | Released anonymous referrals only |
| oversight | demo-oversight-01 | Global audit, no content keys |
| case-admin | demo-admin-01 | Encrypted storage, no content keys through the API |

Assignments are fixed server-controlled fixtures. There is no self-enrollment, reassignment, password recovery or real college account service. Knowing a published password permits login as that fixture account.

POST /api/demo-session is disabled (404). Five wrong logins per minute per account and source IP cause subsequent attempts to return 429 until the window clears. Log out before changing accounts; separate browser profiles also work. See [current contract](HTTP-CONTRACT-v0.5.md).

For a populated mentor walkthrough with **4 counsellors and 12 students**, run
`python3 run.py --presentation`. See [PRESENTATION.md](PRESENTATION.md) for the
complete account list, saved-data location and demonstration steps.
