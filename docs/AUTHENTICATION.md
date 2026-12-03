# Authentication and the HTTP boundary

## Run locally (PowerShell)

Use the local repository at `C:\Users\Rk\go\src\ordersys`. Start your MySQL server first. The existing default is localhost:3307, database ordersys, user root. Set DATABASE_DSN to use a different local setup; never commit real credentials.

```powershell
cd C:\Users\Rk\go\src\ordersys
$env:DATABASE_DSN='root:@tcp(127.0.0.1:3307)/ordersys?parseTime=true&multiStatements=true'
go run ./cmd/migrate up
$env:AUTH_COOKIE_SECURE='false' # localhost HTTP only
$env:APP_ORIGIN='http://localhost:5173'
go run .
# In a second terminal:
cd C:\Users\Rk\go\src\ordersys\frontend
npm ci
npm run dev
```

Open http://localhost:5173. Create an account, then sign in with username or email. For HTTPS deployment, leave AUTH_COOKIE_SECURE unset (Secure defaults true), set APP_ORIGIN to the exact public origin, and use a reverse proxy serving the UI and API on the same origin. Do not enable credentialed CORS for untrusted origins. Vite's dev proxy keeps browser requests same-origin.

Migration 003 adds a nullable, unique username and auth_sessions; existing accounts retain email login. Migration 002 creates users if it has not yet been applied. The migration tool now creates the named database before selecting it. MySQL DDL can implicitly commit: do not assume a failed schema migration rolls back atomically. Back up non-disposable data before schema changes; do not use `down` for a routine start (the existing tool rolls back all versions).

## API contract

All state-changing requests need `X-Requested-With: OrderSys`. JSON endpoints require `Content-Type: application/json`. Browser Origin, when present, must match APP_ORIGIN. Cookies are sent automatically by the same-origin frontend; session tokens are never returned to JavaScript or stored in localStorage.

| Method | Path | Request / result |
|---|---|---|
| POST | /api/v1/auth/register | username, email, password → 201 user; then sign in |
| POST | /api/v1/auth/login | identifier (username or email), password → 200 user + session cookie |
| GET | /api/v1/auth/me | 200 current user or 401 |
| POST | /api/v1/auth/logout | revokes current session and clears cookie → 204 |
| PUT | /api/v1/auth/password | current_password, new_password → revokes every session and clears cookie, 204 |
| GET | /api/v1/products/ | authenticated product listing; page/page_size query parameters |
| GET | /api/v1/products/{id} | authenticated product lookup; ID is a path parameter |
| POST | /api/v1/products/ | admin-only product creation |
| PUT | /api/v1/products/{id} | admin-only existing update semantics |
| DELETE | /api/v1/products/{id} | admin-only deletion |

Auth error responses use `{ "error": "code", "message": "safe description" }`. Outcomes include 400 invalid JSON/input, 401 invalid credentials/session, 403 denied role or CSRF/origin failure, 409 duplicate account, 413 large payload, 415 wrong content type, 429 request limit, and 500 unexpected storage failure. Router-level 404/405 responses may be plain text; the frontend handles both JSON and text.

## Execution flow and decisions

Browser form → JSON.stringify → fetch → chi method/path match → request protection → handler JSON decoder → service validation/bcrypt → Repository interface → database/sql → MySQL → handler JSON encoder → browser JSON.parse → React state.

Login verifies a bcrypt hash, creates 32 cryptographically random bytes as a session token, stores only its SHA-256 hash in MySQL, and sets a host-only HttpOnly, SameSite=Strict cookie (Secure by default). Sessions expire after 12 hours. Each protected request joins the session to the user, so role changes take effect on subsequent requests. Logout deletes the session. Password change verifies the current password and atomically updates the hash and deletes all user sessions. Login locks/rechecks the user password hash before creating a session, preventing a concurrent password change from issuing a session for old credentials.

Passwords use bcrypt's existing dependency and default cost; new passwords require at least 15 Unicode characters and at most 72 UTF-8 bytes, without arbitrary composition rules. Existing passwords still work for login. Usernames and emails are normalized to lowercase; passwords are never trimmed. DB unique constraints handle concurrent duplicate registrations. The registration API cannot choose a role: every new account is customer. An existing trusted administrator must provision admin access directly; public self-promotion is intentionally absent.

Opaque sessions replace the unfinished JWT draft: a single browser app benefits from immediate revocation without signing secrets or refresh-token rotation. A custom header plus an exact Origin check protects state-changing requests; no cross-origin CORS grants are configured. A mutex-protected, bounded in-process rate limiter allows 20 signup/login/password requests per network peer per minute. Behind a reverse proxy, that conservatively shares a bucket; production needs a trusted proxy/edge policy and account-based/distributed throttling. Unknown-account login performs a dummy bcrypt comparison and returns the same message as a wrong password.

Current scope: sign-up, sign-in, sign-out, password change, customer reads/admin writes. Forgotten-password recovery, verified email delivery, MFA, breached-password screening, idle session expiry, global expired-session cleanup, and distributed abuse controls are future work. Email is syntactically validated but not ownership-verified. This is a tested learning implementation, not a completed production identity platform.

Engineering references: [OWASP sessions](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html) and [OWASP CSRF](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html).

## Tests and learning exercises

```powershell
go test ./...
go vet ./...
# Opt into the isolated database test; server user needs CREATE/DROP DATABASE.
$env:MYSQL_TEST_DSN='root:@tcp(127.0.0.1:3307)/?parseTime=true&multiStatements=true'
go test ./... -count=1
cd frontend
npm test
npm run build
```

`main_test.go` creates and drops a uniquely named test database; it never uses the DSN's named database. It exercises real migrations, users, sessions, authorization and product CRUD. The normal suite uses an in-memory repository for isolated HTTP/service failure cases. Tests do not establish browser rendering or every deployment property.

Before running an exercise, predict the status and response: (1) malformed signup JSON; (2) GET instead of POST for login; (3) customer POST to products; (4) GET products with page/page_size; (5) sign in twice, change the password, then reuse either old cookie. Inspect Network headers, payload and response. Do not log passwords or session cookies. Learner predictions and understanding checks are pending.

Revision questions (ask one at a time):

1. What selects a handler: the path alone, or the method and path together?
2. Where does a JSON byte stream become a Go struct, and when is it validated?
3. Why store a session hash instead of its raw cookie value?
4. How do 401 and 403 differ in our product routes?
5. Why must password update and session deletion share a transaction?
