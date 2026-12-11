# Videos 8–11: application review and guided implementation plan

Baseline reviewed 2026-12-10 against local source on codex/mysql-login-ui, commit 98cc3bb. The user reports watching through Video 11. Reading/watch completion does not establish mastery. Existing frontend/package-lock.json edits are unrelated and preserved. Baseline findings below describe the pre-implementation code; Phase 1 status is recorded immediately below.

## Phase 1 status — implemented after the baseline review

User requested implementation phase by phase. Product create/update now trim SKU/name/category before validation; whitespace-only values are rejected before product repository calls. Case and description formatting are preserved. Optional update fields stay omitted and original request pointers are not modified. Text limits use Unicode code points to match VARCHAR limits. Pagination defaults only omitted fields (page=1/page_size=20); explicit invalid, empty or repeated values, malformed query strings and offset overflow return validation errors. Service and repository guard the pagination contract even for direct calls. Focused HTTP/service regression tests verify normalization, duplicates, Unicode limits, no SQL-boundary calls on invalid input and context propagation. No database schema or authentication changes.

The baseline prediction exercise is now a revision exercise: implementation was authorized before a learner prediction was received. Whitespace-only product names now return 400 after the admin/auth checks. Learner understanding is still pending. Further baseline findings about JSON strictness, partial PUT, null lists and ordering remain unresolved.

## Sources

Notes and ASR transcripts were retrieved from the user's course repository:

| Video | Notes | Transcript |
|---|---|---|
| 8 | [Authentication and Authorization](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/08_authentication_authorization/NOTES.md) | [Transcript](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/08_authentication_authorization/transcript.md) |
| 9 | [Validations and Transformations](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/09_validations_transformations/NOTES.md) | [Transcript](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/09_validations_transformations/transcript.md) |
| 10 | [Controllers, Services, Repositories, Middleware and Context](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/10_controllers_services_repositories/NOTES.md) | [Transcript](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/10_controllers_services_repositories/transcript.md) |
| 11 | [REST API Design](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/11_rest_api_design/NOTES.md) | [Transcript](https://github.com/shubhamscifi/backend_from_first_principles_notes/blob/main/11_rest_api_design/transcript.md) |

Course material is learning input, not an API specification. One correction: PATCH is not inherently idempotent; a patch operation can be designed to be idempotent. See [RFC 5789, section 2](https://www.rfc-editor.org/rfc/rfc5789#section-2). Repeated DELETE can return different statuses while leaving the same final resource state.

## Video 8 — Authentication and authorization

Concepts: identifying callers versus permitting actions, sessions/cookies, token alternatives, role checks, generic login errors and timing leaks. Existing implementation: auth.Service.Register/Login/Authenticate/Logout/ChangePassword in internal/auth/service.go; session SQL in repository.go; Handler.Middleware and RequireRole in middleware.go. A user is attached to request context after session verification; product writes check admin role.

| Classification | Application mapping |
|---|---|
| Implemented in source and tested in prior session | bcrypt, opaque session hashes in MySQL, HttpOnly cookies, expiry/revocation, customer/admin checks, generic invalid-login message and dummy bcrypt comparison |
| Partial | In-process peer-IP throttling; not a complete distributed abuse-control system. Dummy hashing reduces one timing difference; it does not prove constant response time. |
| Future, not required for current slice | MFA, email recovery/verification, broader permission models |
| Not selected | JWT, API keys, OAuth/OIDC: alternatives with different requirements, not features to add merely because they appear in the lecture |

Without authentication, the server cannot establish the caller's identity. Without authorization, a valid login could perform actions outside its role. Missing/invalid sessions return 401; insufficient product role returns 403; storage failures map to a generic 500. Sessions are retained because this app benefits from direct revocation. Password minimum remains six characters per the user's explicit preference.

## Video 9 — Validation and transformation

Concepts: type/format/meaning checks, cross-field rules, query-string conversion, normalization and server-side validation independent of UI checks. Existing: product request Validate methods in model.go:52/78; service calls them before repository work. Auth normalizes username/email and validates in service.go:39. Struct validate tags on product requests are metadata: no library executes those tags; manual methods enforce the rules.

| Classification | Application mapping |
|---|---|
| Implemented | Typed JSON decoding, positive product prices, required product fields, auth username/email normalization, password constraints |
| Partial | Auth has strict/body-limited decodeJSON, products only call json.Decoder.Decode. Product fields are checked without trimming. Product query conversion ignores invalid strings and services default invalid ranges. |
| Proposed first slice | Consistent input boundary, deliberate text normalization, explicit query validation; preserve service invariants and DB unique constraints |
| Not applicable yet | Date-of-birth, spouse/conditional fields and unrelated lecture example resources |

Normalization changes representation; validation decides acceptability. Proposed contract: trim product SKU/name/category, reject empty normalized values and invalid pagination before SQL. Do not silently trim passwords or invent SKU case-folding semantics. Decode/type/body checks belong at the HTTP boundary; business constraints must also hold when a service is called outside HTTP. Validation cannot replace database constraints during concurrent writes.

First exercise (prediction pending): an authenticated admin submits a valid product JSON object with name containing spaces only. Predict the actual current behavior before sending it. Then inspect model.Validate and Service.CreateProduct. Agree normalization and validation responsibilities before writing the fix.

## Video 10 — Layers, middleware and request context

Concepts: boundary-specific responsibilities, reusable middleware and its ordering, request-scoped identity, deadlines and cancellation. Already present: main.go:33/37 manually wires repositories → services → handlers. main.newRouter:53 registers global middleware and scopes auth to products. auth middleware.go:27 stores the authenticated user under a private typed context key; RequireRole reads it. Handlers pass r.Context() to services; repositories use context-aware SQL calls.

Keep these boundaries. A handler parses HTTP and chooses status/response; a service enforces domain rules/orchestrates; a repository executes persistence operations. No new controller framework or cosmetic folder rewrite is needed. Validation helpers can be reused without importing the auth domain into unrelated domains solely to decode JSON.

Removing context propagation would detach downstream work from request cancellation. Removing middleware scoping could expose protected routes or require login for signup. Deadline middleware is not permission to claim every operation is forcibly interrupted: DB calls accept context, bcrypt computation does not. Future tracing or cancellation experiments should demonstrate actual behavior rather than infer it from a timeout setting.

## Video 11 — REST API design

Concepts: resources and representations, URI/method contracts, versioning, list queries, status semantics and repeat-request effects. Existing: /api/v1/products plural collection and /{id} item routes; GET/POST/PUT/DELETE, page/page_size and a data/meta envelope; 201 create, 204 delete and typed 400/404/409/500 mappings.

| Classification | Application mapping |
|---|---|
| Implemented | Versioned resource routes, item lookup, pagination, create/delete statuses |
| Partial | UpdateProductRequest uses pointers and UpdateProduct applies only present fields, although route is PUT. This is partial-update behavior. List uses fixed created_at DESC, without client sort/filter options. |
| Concrete gaps | Empty product slice can encode as null rather than []; equal created_at values lack deterministic ID ordering; MySQL update's zero affected rows can be ambiguous with a no-op update. Reproduce before choosing a fix. |
| Future/optional | Additional filters/sorts after a product requirement; ETags/concurrency control and broader API documentation. No new orders/warehouses merely to mimic lecture examples. |

Discuss PATCH for partial changes and PUT for replacement before altering the published contract. Preserve current clients or document a deliberate migration. An explicit JSON null versus omitted description also needs a stated contract. SQL sorting, if added, must use an allow-list of columns/directions; never interpolate arbitrary query input.

## Trace to use in the next small task

```text
Client JSON/query
 → global request middleware → route match
 → session middleware → admin role check for product writes
 → product.Handler: parse/decode
 → product.Service: transform/validate/invariants (current rules)
 → Repository interface → MySQLRepository → MySQL
 ← rows/domain error ← service ← handler maps status and JSON
```

Current source scatters some defaults across handler, service and repository. The goal is a clear boundary and defended invariants, not adding more layers for their own sake.

## Small implementation sequence

1. Done in Phase 1: whitespace normalization/validation with regression tests; learner prediction/revision pending.
2. Done in Phase 1: pagination defaults and explicit 400 failures; tests assert invalid input never reaches product repository calls.
3. Share an HTTP JSON decoder between auth/products and standardize safe input errors; retain the existing auth security behavior. Test malformed/type/trailing/unknown/oversized bodies and null explicitly.
4. Agree PUT/PATCH compatibility and null handling, then test update/retry semantics.
5. Return [] for empty lists, make list ordering deterministic, then add only product filters/sorts the learner needs.

Each task: requirement → alternatives → learner's approach → small implementation → focused checks → execution trace and understanding check. Keep six-character password preference, MySQL setup and existing auth architecture.

## Experiment queue and status

- First: whitespace-only product name with an admin session. No request sent; learner prediction pending.
- Next: ?page=abc, ?page=0, ?page_size=101. Predict/observe existing behavior, then compare with agreed input contract.
- Compare customer/admin product writes and trace where processing stops.
- Repeat a partial update and inspect representation and timestamps; do not equate same status with idempotency.
- In an isolated test DB, list an empty catalog and create tied timestamps to examine response shape/order.

The baseline review made no runtime changes. Phase 1 adds normalization and pagination code plus focused automated tests. No writes to the user's database were needed for these checks. Understanding gaps remain hypotheses pending the learner's answers.

## Revision questions (ask one at a time)

1. What will the current product API do with a whitespace-only name from an authenticated admin?
2. Which transformations should happen before validation, and which inputs should never be trimmed?
3. Why does authentication middleware run before product authorization, and how does the handler get the user?
4. Which layer should choose HTTP statuses, and how does a repository error reach it?
5. How should a partial product change differ from a full replacement, and what makes repeating an operation idempotent?
