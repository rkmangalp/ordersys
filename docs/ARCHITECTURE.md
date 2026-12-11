# OrderSys architecture

Reviewed 2026-12-10. Modular monolith in Go, with MySQL persistence and a React/Vite browser UI. Current domain scope is products and user accounts; orders, warehouses, inventory movement and shipments remain future work.

## Components

| Location | Responsibility |
|---|---|
| main.go | Composition root, newRouter, runServer, request middleware and shutdown |
| health.go | Public healthHandler |
| internal/database | database/sql pool, local defaults, optional DATABASE_DSN |
| internal/product | Models/validation, HTTP handlers, service and SQL repository |
| internal/auth | User model, signup/login/password service, session repository, HTTP handlers, auth/role/request-protection middleware, bounded rate limiter |
| cmd/migrate/migrations | Embedded migration source: products (001), users (002), usernames and sessions (003) |
| frontend/src/App.jsx | Signup/signin, product list/detail, account settings/password change |
| frontend/src/api.js | JSON requests/responses, cookie credentials and CSRF request header |
| main_test.go | Opt-in isolated MySQL and full-router integration test |
| internal/auth/auth_test.go | HTTP/service failure cases, session lifecycle, password policy, limiter concurrency |
| frontend/src/api.test.js | Request contract, 204, JSON/text errors and network failures |

Go uses net/http with chi v5, database/sql/MySQL driver, UUID and x/crypto bcrypt. JWT generation from the unfinished draft was replaced with revocable opaque sessions. No GORM, Redis or task queue is introduced. Root migrations/ contains historical product SQL copies; cmd/migrate embeds its own migration directory.

## Request flow

```text
React form → JSON.stringify → fetch (same origin)
  → Vite proxy in development → net/http → chi router
  → request ID / logger / recovery / timeout / CSRF+Origin check
  → method + versioned path → auth session middleware when protected
  → role middleware for product writes
  → handler Decode → service validation/business rules → repository
  → parameterized SQL → MySQL
  ← row/domain error ← HTTP status + Encode ← JSON.parse ← React state
```

Static routes include /health and /api/v1/auth/login. Product /{id} uses a path parameter; page/page_size are query parameters. Public registration/login are bounded and rate-limited. Auth routes are mounted once under /api/v1/auth, correcting the repeated version prefix in the local draft. Router 404/405 remain plain text; auth and product handler errors are JSON. The frontend handles both formats.

## Authentication and authorization

Registration normalizes username/email, validates input, hashes the password with bcrypt and inserts a customer account. Unique DB constraints arbitrate duplicates. Login accepts username or email, compares the password hash and writes a SHA-256 hash of a random 256-bit session token to MySQL. Only the raw token goes into an HttpOnly, SameSite=Strict, host-only cookie, with Secure enabled by default. It is absent from response JSON and JavaScript storage. Sessions expire absolutely after 12 hours.

Protected requests join auth_sessions to users to retrieve the current role. Customers can read products; admins can also create, update and delete them. Registration cannot choose admin. Trusted admin provisioning is manual in this learning stage. Logout deletes the current session; password change requires the old password and atomically updates its hash and deletes all sessions. Login locks and rechecks the user hash before writing a session, protecting against concurrent password changes.

Mutating requests require X-Requested-With: OrderSys and, when present, an exact configured Origin. Cross-origin CORS access is not granted. The peer-IP rate limiter is in-process and bounded; reverse-proxy/distributed deployment requires a deliberate trusted-proxy and abuse-control design. Password recovery, email verification, MFA, breached-password screening and idle expiry remain future work.

## Startup, configuration and checks

The application opens and pings MySQL before listening on :8080. Defaults remain localhost:3307/ordersys; DATABASE_DSN optionally overrides them. Pool limits are 25 open/5 idle, with 5-minute lifetime and 1-minute idle lifetime. HTTP read/write/idle timeouts are 10/15/60 seconds; request timeout is 15 seconds and graceful shutdown allows 10 seconds. Do not trust forwarded IP headers without an explicit proxy boundary.

APP_ORIGIN defaults to http://localhost:5173. Set AUTH_COOKIE_SECURE=false only for localhost HTTP. Production needs HTTPS, the exact public APP_ORIGIN and same-origin API/UI routing. See AUTHENTICATION.md for startup, endpoints, design trade-offs and exercises.

Verification on 2026-12-02: Go suite and vet passed; real MySQL integration passed on an isolated server/database; frontend request tests and production build passed. The Go race detector could not run because no C compiler is installed. Browser interaction/visual verification is still pending; automated request tests and compilation do not establish visual correctness.

## Evolution

2026-12-10 Phase 1: product services normalize SKU/name/category by trimming surrounding Unicode whitespace before validating and checking uniqueness. Case and description formatting are preserved; optional update fields remain optional and caller-owned pointers are not mutated. Text limits count Unicode code points to match VARCHAR character limits. Product list handlers parse query strings into integers, default only omitted page/page_size to 1/20, and reject invalid/empty/repeated/malformed parameters. Services and repositories also guard pagination ranges and offset overflow. Invalid requests return 400 before product repository work. Focused HTTP/service tests cover these behaviors without a real DB. Architecture and request context propagation are preserved.

Remaining phases: shared strict JSON boundary for auth/products; PUT/PATCH and null contract; empty-list [] and deterministic ordering, followed by justified filters/sorts. Product PUT still applies only supplied fields; empty lists may still serialize null and ordering has no ID tie-breaker. See VIDEO_08_11_REVIEW.md. Keep HTTP parsing/status selection in handlers, invariants in services and SQL operations in repositories.

2026-11-27 baseline found partial auth, stale architecture docs, unused chi import and absent health handler. The 2026-12-02 slice implements the account UI/session flow and resolves those build blockers. Preserve the domain/service/repository boundaries and add complexity only when the application or a learning exercise justifies it.
