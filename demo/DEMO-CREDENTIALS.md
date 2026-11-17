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

POST /api/demo-session remains available unchanged. Login failures are
limited to 5 per minute per client (429).
