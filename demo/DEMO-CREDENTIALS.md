# Demo credentials (synthetic, published)

Persona logins for POST /api/login. Username is the role word; the password
is the string after the slash. These are published demo fixtures, not
secrets, and not college authentication.

| Username    | Role        | Password          |
|-------------|-------------|-------------------|
| student     | student     | demo-student-01   |
| counsellor  | counsellor  | demo-counsellor-01|
| authority   | authority   | demo-authority-01 |
| oversight   | oversight   | demo-oversight-01 |
| case-admin  | case-admin  | demo-admin-01     |

POST /api/demo-session is disabled (404). Login failures are limited to five per minute per account and source IP, then 429. Log out before changing accounts. Different browser profiles can each use their own account. See HTTP-CONTRACT-v0.2.md for session/key boundaries.
