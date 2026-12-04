# Order & Inventory Management Platform

A production-style backend system built from first principles — learning in public.

## Project Overview

This is a **modular monolith** implementing an Order and Inventory Management Platform, built progressively following the [Backend from First Principles](https://youtube.com/playlist?list=PLui3EUkuMTPgZcV0QhQrOcwMPcBCcd_Q1) course.

### Current Phase: Phase 1 — Backend Fundamentals

- [x] Basic HTTP server with `net/http`
- [x] Request routing with `http.ServeMux`
- [x] JSON serialization
- [x] Request logging middleware
- [x] Graceful shutdown with signal handling
- [x] Server timeouts (read, write, idle)

### Planned Phases

| Phase | Focus |
|-------|-------|
| 1 | HTTP server, routing, middleware, JSON |
| 2 | REST APIs, SQL, database, migrations, GORM |
| 3 | Auth (sessions, JWT, RBAC), security |
| 4 | Caching (Redis), async (Kafka, workers), Temporal |
| 5 | Observability, resilience, config |
| 6 | Testing, profiling, load testing |
| 7 | Distributed systems, Docker, Kubernetes |

## Quick Start

```bash
# Clone
git clone https://github.com/rkmangalp/ordersys.git
cd ordersys

# Initialize module (first time only)
go mod tidy

# Run server
go run .

# Test endpoints
curl http://localhost:8080/health
curl http://localhost:8080/api/v1/products
```

## Project Structure (Evolving)

```
ordersys/
├── main.go           # Entry point, server setup
├── go.mod            # Module definition
├── .gitignore
├── README.md
└── docs/             # Documentation (grows with project)
    ├── ROADMAP.md
    ├── LEARNING_LOG.md
    ├── ARCHITECTURE.md
    ├── DECISIONS.md
    ├── INTERVIEW_NOTES.md
    └── TASKS.md
```

## Learning Log

| Date | Concept | Exercise |
|------|---------|----------|
| 2026-11-25 | HTTP server, net/http, graceful shutdown | Minimal server with health + products endpoints |

## Engineering Principles

1. **Learn by building** — No copy-paste without understanding
2. **Start simple** — Stdlib first, frameworks later
3. **Document decisions** — Every architectural choice in `docs/DECISIONS.md`
4. **Test as you go** — Table-driven tests, integration tests
5. **Observe everything** — Structured logging, metrics, tracing

## License

MIT — Learning project, use freely.
## Account UI and authentication

See [docs/AUTHENTICATION.md](docs/AUTHENTICATION.md) for MySQL migrations, local startup, signup/login, password changes, permissions, and tests. Product endpoints now require sign-in; writes require an administrator.

## One-command local startup (Windows)

From the repo directory run:

```powershell
powershell -ExecutionPolicy Bypass -File .\start-local.ps1
```

The launcher checks MySQL (default 127.0.0.1:3306), uses DATABASE_DSN if already set or prompts for the password without saving it, applies migrations, prepares sample products, installs missing frontend dependencies, and starts the backend on 8080 and UI on 5174 with the matching APP_ORIGIN. It waits for readiness and opens the UI. Keep its terminal open; Ctrl+C stops its server process trees. Existing servers on either port must be stopped first. If MYSQL80 is stopped and Windows denies startup, run `Start-Service MYSQL80` once from an administrator PowerShell and retry. MySQL remains running when the app stops.

Options: `-SkipSeed`, `-NoBrowser`, `-FrontendPort 5175`, `-MySqlPort 3307`, `-MySqlUser otheruser`. DATABASE_DSN overrides the MySQL connection options. Credentials are never written to a file or passed as process arguments. Server logs are kept in a per-run temporary folder displayed at startup. The launcher does not stop programs that already own its ports.

Launcher checks: `powershell -ExecutionPolicy Bypass -File .\scripts\test-start-local.ps1`. These verify syntax, port detection, command failure propagation and HTTP readiness retries; they do not replace an authenticated end-to-end launch against your database.
