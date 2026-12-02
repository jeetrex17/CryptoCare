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

## Present from another laptop

Keep CryptoCare running on the host laptop in one terminal:

```bash
python3 run.py --presentation
```

In a second terminal, from the same `demo` directory:

```bash
python3 share.py
```

The sharing command prints a public **HTTPS URL** and a separate, randomly
created **presentation access code**. On the presenting laptop, open that URL,
enter the access code, then sign in with one of the CryptoCare accounts above.
Keep both terminals running and the host laptop awake and connected to the
internet. Ctrl+C in the sharing terminal closes public access without stopping
the local app or changing cases. Use `python3 share.py --status` to see the active link and code, or
`python3 share.py --stop` to stop a tunnel started from this checkout.
The link and access code change when sharing
restarts. They are saved locally in `demo/data/presentation-share.json` with mode
0600 and are excluded from Git. The gateway cookie expires after 8 hours.

By default the launcher uses the SSH-based [tunnl.gg service](https://tunnl.gg/).
It verifies the service's published ED25519 host fingerprint and does not send
your personal SSH keys or load your SSH configuration. OpenSSH must be installed.
A free tunnel keeps its URL for its connection, with a 2-hour inactivity timeout
and a 24-hour maximum session. The provider may show a one-time safety notice
before the access-code page. Continue only when it is the link you just created.
Free tunnel services have no guaranteed availability.

If necessary, `python3 share.py --provider localhost-run` uses localhost.run.
That provider can rotate free domains during a session. If it rotates yours,
the terminal and saved details update to the new URL. Reopen that URL and enter
the same access code.
The gateway and application both remain bound to loopback. The gateway accepts
only the assigned public hostname, requires a secure access cookie, rejects
foreign or missing POST origins, and preserves the application's bearer-token
login and account checks. Fabric ports are not exposed. Only the temporary web
presentation passes through the relay provider, which terminates public HTTPS.
Use this for the fictional dataset and end sharing after the presentation.

Optional: if the network supports Cloudflare Quick Tunnels, install the official
`cloudflared` executable and use `python3 share.py --provider cloudflare` instead.
A managed executable can also be supplied with `--cloudflared /path/to/cloudflared`.
The same access-code gateway applies. Cloudflare's default URL and Origin headers
must be preserved, so do not add a Host-header override.

Gateway regression tests: `python3 -m unittest discover -s tests -p test_share.py`
From `demo`, `node tests/share.mjs` performs a read-only public HTTPS smoke test
against a running presentation tunnel and the populated fictional dataset. It
checks access-code rejection, secure browser crypto, login, decrypted notes and
student consent visibility without changing case records.
