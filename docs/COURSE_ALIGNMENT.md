# Course-to-application learning tracker

Updated 2026-12-02. Source: C:\Users\Rk\go\src\ordersys. Watching, having code and independently explaining it are separate milestones.

## Learning agreement

Default to Learning Mode: one concept, one code trace and one experiment in a small session. Ask the learner to predict the outcome before revealing it, then ask understanding questions one at a time and wait. Build Mode is explicitly requested for this account/UI slice. Debugging Mode uses hypotheses and evidence. Preserve existing work and architecture. Do not use employer code/data/credentials.

Course source: https://github.com/shubhamscifi/backend_from_first_principles_notes. Notes and transcripts for Videos 5–7 were retrieved for this session. Videos 1–4 were reported watched in the previous session; their detailed lecture mapping remains pending. Authentication is Video 8 in that repository: the learner reports some exposure, not completion.

| Video | Topic | Watched | Learning status |
|---|---|---|---|
| 1 | Roadmap | Complete, user reported | Understanding check pending |
| 2 | Walk the Path | Complete, user reported | Understanding check pending |
| 3 | What Is a Backend | Complete, user reported | Understanding check pending |
| 4 | Benefits of First Principles | Complete, user reported | Understanding check pending |
| 5 | Understanding HTTP | Complete, user reported | App mapping prepared; learner experiments/revision pending |
| 6 | Routing in Backend | Complete, user reported | Implemented in this slice; independent explanation pending |
| 7 | Serialization and Deserialization | Complete, user reported | Implemented in this slice; independent explanation pending |
| 8 | Authentication and Authorization | Partial exposure only | User explicitly requested account functionality; completion not assumed |

## Video 5 — Understanding HTTP

Sources: [notes](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/05_understanding_http/NOTES.md), [transcript](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/05_understanding_http/transcript.md).

Concept mapping: client/server and stateless requests, message headers/body, methods and status codes → main.go newRouter/runServer, auth.Handler.RegisterRoutes, product.Handler.RegisterRoutes, auth.decodeJSON/writeJSON, frontend api.request. Cookies carry a session reference on each request; MySQL supplies the remembered identity.

Existing: HTTP server, product CRUD and lifecycle. New: auth POST/GET/PUT routes, session cookie, 201/204 and consistent auth errors, no-store auth responses, request-origin protection. Partial/future: caching, compression, content negotiation beyond JSON, multipart/chunked upload and public HTTPS termination are not added because this slice does not need them. CORS is avoided through a same-origin frontend proxy rather than permissive cross-origin configuration.

Automated experiments: malformed/large/wrong-content-type requests, unauthorized vs forbidden, HTTP error handling and real product CRUD. Learner predictions/DevTools inspection: pending. Decision: introduce only methods needed by real resources, preserving product API semantics. Understanding gaps: method safety/idempotence, cookie transport versus server-side session state. Revision prompts: see AUTHENTICATION.md.

## Video 6 — Routing in Backend

Sources: [notes](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/06_routing_in_backend/NOTES.md), [transcript](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/06_routing_in_backend/transcript.md).

Concept mapping: static/dynamic paths, path vs query parameters, pagination, nested routes, versioning and catch-all → main.go newRouter (/api/v1), auth.Handler.RegisterRoutes (/auth), product.Handler.RegisterRoutes (/products and /{id}), product.ListProducts (page/page_size), router NotFound. Existing routing/pagination remain. New work fixes the duplicate auth prefix and scopes session/role middleware. Version deprecation is future work; deeper nested domain resources are unnecessary until orders/inventory exist.

Automated experiments: incorrect login method returns 405, duplicated prefix returns 404, ID lookup and paginated listing execute against MySQL. Learner exercises: predict path/method matching and compare a resource ID with a page query. New features: versioned auth endpoints and protected product routes. Decision: keep chi and domain modules. Understanding gap: how nested route and middleware scopes compose. Independent trace/revision: pending.

## Video 7 — Serialization and Deserialization

Sources: [notes](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/07_serialization_deserialization/NOTES.md), [transcript](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/07_serialization_deserialization/transcript.md).

Concept mapping: common wire representation across languages, text vs binary formats, JSON syntax, objects and request/response flow → frontend JSON.stringify, auth.decodeJSON, request structs/json tags in auth/model.go, handler writeJSON, frontend response parsing. Product handlers retain their existing JSON implementation. Binary serialization is not needed here.

New auth boundary limits bodies, rejects malformed/trailing JSON and unknown fields, validates decoded values separately, and omits PasswordHash using json:"-". Tests verify no hash leakage and readable non-JSON errors; 204 responses have no JSON body. Decision: keep JSON/net/http instead of adding a serialization framework. Learner experiment: alter a JSON field/type and inspect the response; pending. Understanding gap: decoding is not validation or authorization. Revision: trace a JavaScript object to Go and back without memorizing framework APIs.

## Account slice — partial Video 8 exposure, explicit Build Mode

Implemented: username/email signup and login, bcrypt, MySQL-backed revocable opaque sessions, logout, signed-in password change, customer reads/admin writes, CSRF/origin checks, bounded request throttling, account UI/product list/detail/settings. Full flow and trade-offs are in AUTHENTICATION.md and ARCHITECTURE.md.

Not implemented: forgotten-password email flow (learner chose signup and signed-in changes), email ownership verification, MFA and production-scale abuse controls. Orders/inventory, Redis/Kafka/Temporal/GORM remain future work. Admin role assignment cannot be requested publicly. Session cookies replace the unfinished JWT draft to simplify revocation in one browser app.

Checks: Go suite and vet passed, including an opt-in isolated MySQL migration/account/product test; five frontend API tests and Vite production build passed. Race detector unavailable because no C compiler is installed. Browser interaction and visual QA pending. No changes were made to existing user database contents for tests. Migrations are provided for the user's normal MySQL instance and have not been applied there.

## Session report / resume point

- Lecture completed: learner reports 5–7 watched; 8 remains partial.
- Concepts: HTTP contract, routing/parameters, JSON boundary, authentication versus authorization.
- Files/functions: main.newRouter, auth.Handler methods/decodeJSON, auth.Service methods, auth.MySQLRepository session/password operations, product.RegisterRoutes, frontend App and api.request.
- Experiments: automated negative HTTP cases, real MySQL CRUD/session flow, frontend request parsing; learner-led prediction exercises pending.
- Features: account UI and MySQL session/password lifecycle; protected products.
- Decisions: preserve layered monolith/chi/MySQL; use opaque cookie sessions, bcrypt and DB-enforced uniqueness; no public admin elevation.
- Independent explanation target: trace form → JSON → router → middleware → handler → service → repository → MySQL → response/UI, and explain failures.
- Five revision questions: listed in AUTHENTICATION.md; ask only the first and wait.
- Gaps: HTTP idempotence, validation vs decoding, CSRF, transaction/concurrent-login behavior, role boundaries.
- Next session: run local MySQL, migrate, open UI and predict one experiment before execution. Start by tracing POST /api/v1/auth/login together. Do not mark mastery from passing tests.
