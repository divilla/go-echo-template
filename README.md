# go-echo-template

A pragmatic, lightweight Go HTTP API template built on **Echo v5**, **pgx/v5**, and **zerolog**.

Designed for clean, maintainable services—whether you are building a standalone **microservice**, a **modular monolith**, or a **monorepo** (including multi-service or full-stack monorepos)—without the ceremony of heavy enterprise frameworks.

> **Using AI coding agents?** Architecture rules, boundaries, and quality gates live in [AGENTS.md](AGENTS.md).

## Highlights

- **Screaming Architecture** — Business features sit right under `internal/<module>/` (e.g., `internal/todos/`), making the domain immediately obvious while keeping reusable infrastructure isolated in `pkg/`.
- **Full `zerolog` + Echo v5 Integration** — Structured logging wired directly into Echo's `slog` logger and request-logging middleware, alongside validated `X-Request-ID` propagation, security headers, body limits, timeouts, and graceful shutdown.
- **Unified Custom Errors (`pkg/errs`)** — A single `ErrorResponse` type that doubles as a Go `error` and JSON API payload (`messages` + field-level `fields`), with built-in HTTP constructors, sentinel errors, `validator/v10` translation, and cause-based logging (internal causes log at `ERROR` and never leak to clients).
- **Layered Configuration (`pkg/config`)** — Zero-boilerplate config via defaults → optional root `config.yaml` → `.env` → OS environment variables, including configurable `pgxpool` sizing and secret masking (`json:"-"`).
- **SQL Migrations & Seed Workflow** — First-class `golang-migrate` support (`db/migrations/`) plus optional database creation and idempotent seed scripts (`db/sql/`).
- **Auto-Generated Swagger UI** — OpenAPI/Swagger 2.0 docs generated from handler annotations (`make swag-v1`) and served at `/swagger` when `SWAGGER_ENABLED=true`.
- **Thorough Testing & Quality `Makefile`** — Strict `golangci-lint` v2 config, race-detected unit tests with an enforced **100% service coverage gate**, declarative HTTP integration tests via [APIHydra](https://github.com/divilla/apihydra), and a polished `Makefile` tying everything together.
- **Production-Ready Containers & CI** — Multi-stage `scratch` `Dockerfile`, Docker Compose stack with PostgreSQL, `/healthz` + `/readyz` probes, and GitHub Actions CI.

## Tech Stack

| Category | Libraries & Tools |
| :--- | :--- |
| **HTTP & Routing** | [Echo v5](https://github.com/labstack/echo) (RPC-style JSON endpoints) |
| **Database & Migrations** | [pgx/v5](https://github.com/jackc/pgx) (`pgxpool`), [golang-migrate](https://github.com/golang-migrate/migrate) |
| **Logging** | [zerolog](https://github.com/rs/zerolog) (integrated into Echo via `slog`) |
| **Validation** | [validator/v10](https://github.com/go-playground/validator) + English translations |
| **Configuration** | [cleanenv](https://github.com/ilyakaznacheev/cleanenv) + [godotenv](https://github.com/joho/godotenv) |
| **API Docs** | [swaggo/echo-swagger v2](https://github.com/swaggo/echo-swagger) + `swag` |
| **Testing & Quality** | [testify](https://github.com/stretchr/testify), [APIHydra (`apih`)](https://github.com/divilla/apihydra), `golangci-lint` v2, `govulncheck` |

## Project Structure

The codebase follows **Screaming Architecture** with a clean split between domain code (`internal/`) and domain-blind reusable infrastructure (`pkg/`):

```text
cmd/server/       # Minimal entrypoint (embeds time/tzdata)
internal/
├── app/          # Wiring, Echo setup, middleware, error handler, health & Swagger routes
├── models/       # Shared domain entities and request/response DTOs
└── todos/        # Reference business module (api.go, service.go, service_test.go, repo.go)
pkg/
├── config/       # Layered YAML / .env / environment configuration
├── db/           # PostgreSQL pgxpool initialization & pool limits
├── errs/         # Custom ErrorResponse, HTTP constructors, and sentinel errors
├── httpx/        # Echo validator, BindValidate helper, and HTTP error mapping
└── logger/       # zerolog setup
db/               # SQL migrations (db/migrations/) and optional create/seed scripts (db/sql/)
docs/             # Generated Swagger 2.0 artifacts (via make swag-v1)
int-tests/        # Declarative APIHydra HTTP integration test suites
scripts/          # Coverage enforcement and integration test runner scripts
```

## Quickstart

**Prerequisites:** Go 1.26+, Docker & Docker Compose, and `curl`/`jq`/`git` (for integration tests). Install dev CLIs anytime with `make bin-deps`.

```bash
cp .env.example .env       # or: cp config.yaml.defaults config.yaml
make compose-up            # start PostgreSQL
make db-migrate-up         # apply SQL migrations
make db-seed               # optional: insert sample todos
make run                   # start API at http://localhost:8080
```

With `.env` copied from `.env.example`, Swagger UI is enabled at `http://localhost:8080/swagger`, liveness/readiness probes are at `/healthz` and `/readyz`, and the sample module is exposed at `/api/v1/todos/{list,get,create,update,delete}`.

Prefer running everything in Docker?

```bash
make compose-up-all        # build and run PostgreSQL + API
make db-migrate-up         # apply migrations on a fresh volume
make compose-down          # stop containers (or make docker-rm-volume to reset data)
```

## Configuration

Configuration resolves in order of increasing precedence: **built-in defaults → `config.yaml` → `.env` → OS environment variables**. Both `config.yaml` and `.env` are gitignored; inspect [config.yaml.defaults](config.yaml.defaults) and [.env.example](.env.example) for the complete list of server, `pgxpool`, log level, and Swagger options.

## Testing & Makefile Workflow

Testing is split cleanly into two layers:

- **Unit tests (`make test`, `make cover`)** — Fast, race-detected tests with hand-written fakes. `make cover` enforces **100% coverage** across every function in every module's business logic (`internal/<module>/service*.go`).
- **Integration tests (`make int-tests`)** — End-to-end HTTP tests in `int-tests/` powered by [APIHydra (`apih`)](https://github.com/divilla/apihydra), organized per module (`int-tests/todos/`). Running `make int-tests` automatically reuses a running server or builds, starts, waits for `/readyz`, executes the suite, and shuts it down cleanly.

The `Makefile` wraps the full day-to-day workflow (run `make help` for all targets):

| Command | Purpose |
| :--- | :--- |
| `make pre-commit` | Full quality gate: format (`go fix` + `golangci-lint fmt`), lint, race tests, and 100% service coverage check |
| `make int-tests` | Run APIHydra integration tests (supports `APIH_TARGET=...` and `APIH_FLAGS=...`) |
| `make swag-v1` | Regenerate Swagger 2.0 docs in `docs/` |
| `make db-migrate-create NAME=<name>` | Create a new timestamped `.up.sql` / `.down.sql` migration pair |
| `make db-migrate-up` / `db-migrate-down` | Apply pending migrations or roll back the last step |
| `make deps` / `make deps-audit` | Tidy/verify `go.mod` and run `govulncheck` |
| `make bin-deps` | Install all required CLI tools (`golangci-lint`, `govulncheck`, `swag`, `migrate`, `apih`) |
