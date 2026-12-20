# ARCHITECTURE.md — Backend Agent Specification

> **MANDATORY SPECIFICATION FOR CODING AGENTS**
> Read this entire document before creating, moving, or editing any file in this Go backend.
> All rules below are binding unless explicitly overridden by the user.
> Before adding or modifying a business module, inspect `internal/todos/` as the canonical reference implementation.
> Do not report a task complete until the mandatory quality gates in Section 8 exit `0`.

**Stack:** Go 1.26+ · Echo v5 (`github.com/labstack/echo/v5`) · pgx/v5 (`pgxpool`) · zerolog · cleanenv · validator/v10 · echo-swagger/v2

---

## 1. Core Boundaries: `pkg/` vs. `internal/`

Use two rules to place every file: **domain awareness** and **wrapper vs. adapter**.

- **`pkg/` — Domain-Blind Infrastructure & Wrappers**
  - Holds reusable infrastructure wrappers (`config`, `db`, `logger`, `httpx`, reusable external client wrappers `pkg/<client>`), shared error primitives (`errs`), and generic helpers.
  - **Wrapper definition:** Encapsulates a third-party library, SDK, or protocol to configure, simplify, or augment it. Speaks only stdlib types, primitives, or its own generic/vendor types.
  - **Portability test:** Every package under `pkg/` MUST be copy-pasteable verbatim into an unrelated Go backend with zero domain edits.
  - **Hard rule:** `pkg/` MUST NEVER import `internal/...` and MUST NEVER know about domain entities, DB tables, business routes, or module services.

- **`internal/` — Application-Specific Code (Business Logic + Business Adapters + Wiring)**
  - Holds everything that knows about *this* application's domain, models, tables, endpoints, or wiring.
  - **Why `api.go`, `repo.go`, and `adapter*.go` live in `internal/<module>/` (NOT `pkg/`):** Even though they touch HTTP, SQL, or external SDKs, they are **business-facing adapters** built to support `service*.go`.
  - **Adapter definition:** Translates between generic infrastructure (`echo`, `pgxpool`, `pkg/<client>`, or a direct SDK) and `internal/<module>/service*.go` + `internal/models` + `pkg/errs`. Contains translation only—zero business rules.
  - **Optional `pkg/<client>` split:** Create a `pkg/<client>` wrapper when an external client is shared across modules or when wrapping meaningfully simplifies setup, auth, retries, or error handling. For a single-module integration with a clean SDK, `internal/<module>/adapter*.go` MAY call the SDK directly. Either way, external I/O MUST remain behind a `service*.go` port interface + `adapter*.go`—never directly in `service*.go`.

### Placement Decision Table

| If the code... | Place it in | Never place it in |
| :--- | :--- | :--- |
| Loads env/YAML config, creates `pgxpool`, initializes `zerolog` | `pkg/config`, `pkg/db`, `pkg/logger` | `internal/<module>/` |
| Provides reusable Echo bind/validate/error plumbing | `pkg/httpx`, `pkg/errs` | `internal/app/`, `api.go` |
| Wraps a third-party client reused across modules (or needing shared config/retries/auth) | `pkg/<client>` | `internal/<module>/` |
| Integrates a third-party service with a module (DTO/error translation, port implementation) | `internal/<module>/adapter*.go` | `pkg/`, `service*.go` |
| Executes SQL queries against app tables | `internal/<module>/repo.go` | `pkg/db/`, `service*.go`, `api.go` |
| Registers module HTTP routes, binds/validates requests, maps service errors to HTTP | `internal/<module>/api.go` | `pkg/httpx/`, `internal/app/` |
| Enforces domain rules, orchestration, normalization, semantic validation, port interfaces | `internal/<module>/service*.go` | `api.go`, `repo.go`, `internal/models/` |
| Defines shared entities or request/response DTO structs (with `json`/`validate`/Swagger tags) | `internal/models/` | `pkg/`, `service*.go` |
| Wires `pkg/` infrastructure, Echo middleware, health probes, and modules for this binary | `internal/app/` | `cmd/server/`, `pkg/` |
| Bootstraps the binary (`main()`) | `cmd/server/main.go` | — |

---

## 2. Dependency Direction Map & Matrix

Dependencies MUST flow strictly downward and left-to-right. Everything wires into `internal/app`; nothing imports `internal/app` except `cmd/server`.

```text
cmd/server
    │
    ▼
internal/app   (composition root — imports & wires everything; only cmd/server imports app)
    │
    ├──────────────────────────────────────────┬────────────────────────────────┐
    ▼                                          ▼                                ▼
┌────────────────────────────── internal/<module>/ ─────────────────────────────────┐
│                                                                                   │
│    api.go   ────────►   service*.go   ──(port interface)──►   repo.go / adapter*.go
│   (inbound)             (business)                                 (outbound)     │
│       │                      │                                         │          │
└───────┼──────────────────────┼─────────────────────────────────────────┼──────────┘
        │                      │                                         │
        ├──────────────────────┴─────────────────────────────────────────┤
        ▼                                                                ▼
internal/models                                                        pkg/*
(leaf: stdlib only)                                      (reusable wrappers & helpers)
                                                                         │
                                                                         ▼
                                                                 stdlib / 3rd-party
```

*Each module (`internal/<module>/`) is a single Go package (`package <module>`). Boundaries between `api.go`, `service*.go`, `repo.go`, and `adapter*.go` are enforced by convention and wiring in `internal/app`, not by separate Go packages.*

### Dependency Direction Matrix

Read each row as: **"May `<Row>` import or reference `<Column>`?"**

| From ↓ / To → | `app` | `api` | `service` | `repo` / `adapter` | `models` | `pkg/*` | 3rd-party |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| **`cmd/server`** | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **`internal/app`** | — | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| **`api.go`** *(inbound)* | ❌ | — | ✅ | ❌ | ✅ | ✅ *(httpx, errs)* | ✅ *(echo)* |
| **`service*.go`** *(business)* | ❌ | ❌ | ✅¹ | 🔌² | ✅ | ✅ *(errs, pure helpers)*³ | ✅ *(pure/in-process)*³ |
| **`repo.go` / `adapter*.go`** *(outbound)* | ❌ | ❌ | ❌ | — | ✅ | ✅ *(errs, `pkg/<client>`, helpers)* | ✅ *(pgx in `repo`; direct SDK in `adapter`)* |
| **`internal/models`** *(leaf)* | ❌ | ❌ | ❌ | ❌ | — | ❌ | ❌ *(stdlib only)* |
| **`pkg/*`** *(wrappers & helpers)* | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ *(sibling `pkg/*`)* | ✅ *(wrapped libs, or stdlib only)* |

1. **Cross-service calls:** Sibling services in the same module MAY call each other directly. Cross-module calls MUST NEVER import another module package—define a narrow consumer interface in the caller's `service*.go` (using `internal/models` and `pkg/errs`), inject the implementing service in `internal/app/init.go`, keep runtime dependencies acyclic, and never touch another module's `api`, `repo`, or `adapter`.
2. **🔌 Port interface only:** `service*.go` defines narrow port interfaces (e.g., `Repository`) and invokes them; `internal/app/init.go` injects concrete `*Repo`/`*Adapter`. `service*.go` MUST NEVER reference concrete `Repo` or `Adapter` types. `repo.go` and `adapter*.go` MUST NEVER reference or call `service*.go`.
3. **Pure vs. I/O boundary in `service*.go`:** Pure, in-process `pkg/*` helpers and third-party libraries (e.g., UUID generation, decimal math, crypto/hashing) are ALLOWED in `service*.go`. Transport (`echo`, HTTP status codes), persistence (`pgx`/SQL), and external I/O SDKs/clients (HTTP APIs, caches, queues, mailers, object storage) are FORBIDDEN in `service*.go`—route all external I/O through a port interface + `repo.go`/`adapter*.go`.

---

## 3. Repository Layout

```text
cmd/server/main.go        # Thin entrypoint calling app.Init() (embeds time/tzdata)
internal/app/             # Composition root: bootstrap, Echo setup, middleware, error handler, wiring
  └── init.go             # Init(), Echo setup, /healthz, /readyz, /swagger*, Swagger metadata, module wiring
internal/models/          # Shared leaf data structs: entities & request/response DTOs (stdlib only)
internal/<module>/        # Business module directly under internal/ (never internal/modules/<module>/)
  ├── api.go              # Inbound HTTP adapter (Echo handlers + Swagger comments)
  ├── service*.go         # 1..n services (service.go, service_<name>.go): business logic & port interfaces
  ├── service*_test.go    # Unit tests for service*.go (hand-written fakes; 100.0% coverage required)
  ├── repo.go             # Outbound PostgreSQL adapter using *pgxpool.Pool
  └── adapter*.go         # Outbound external service adapter (adapts pkg/<client> or direct SDK to a port)
pkg/                      # Domain-blind infrastructure wrappers, shared errors, reusable helpers
  ├── config/             # Environment + YAML config loader (cleanenv + godotenv)
  ├── db/                 # PostgreSQL pgxpool configuration & initialization
  ├── errs/               # Sentinel errors (ErrUnauthorized, ErrForbidden, ErrNotFound, ErrConflict, ErrNilRequest) & ErrorResponse constructors/WithCause
  ├── httpx/              # Echo CustomValidator, BindValidate[T], HTTPError, StatusClientClosedRequest (499)
  └── logger/             # zerolog setup
docs/                     # Generated Swagger files (docs.go, swagger.json, swagger.yaml) — NEVER hand-edit
db/migrations/            # golang-migrate SQL migrations (*.up.sql / *.down.sql)
db/sql/                   # Manual SQL setup/seed scripts (create.sql, seed.sql)
int-tests/                # APIHydra (`apih`) HTTP integration test suite
  ├── root.yaml           # Stage 0: suite root defaults (base_url, Accept header, timeout, retries, cookies)
  ├── health-steps.yaml   # Stage 0: health/readiness probes & shared setup (runs before Stage 1 modules)
  └── <module>/           # Stage 1: per-module suite mirroring internal/<module>/ (canonical ref: int-tests/todos/)
      ├── defaults.yaml   # Module defaults (base_path: /api/v1/<module>, Content-Type, disable_cookies)
      └── *-steps.yaml    # Ordered scenario files (01-crud-steps.yaml, 02-errors-steps.yaml, ...)
config.yaml               # Local YAML config (gitignored; copy from config.yaml.defaults)
config.yaml.defaults      # Reference YAML config documenting all keys & defaults (not loaded at runtime)
.env.example              # Reference env config documenting all env vars (not loaded at runtime)
```

Include only the files a module actually needs (e.g., omit `repo.go` if a module has no DB table; omit `adapter*.go` if it has no external integration).

---

## 4. Layer Specifications

### `internal/models/`
- **Leaf package:** stdlib imports ONLY.
- **Allowed contents:** Shared entities (e.g., `Todo`) and request/response DTOs (e.g., `TodoIDRequest`, `TodoCreateRequest`, `TodoUpdateRequest`) with `json`, `validate`, and Swagger (`format`, `minLength`, `example`) tags.
- **Forbidden contents:** Business logic or behavior methods, port interfaces (keep in `service*.go`), error types (keep in `pkg/errs/`), third-party/DB/HTTP imports.
- **Why it exists:** Allows modules to share structs in cross-module consumer interfaces without importing each other, and keeps Swagger schema names clean (`models.<Type>`).
- **Tag alignment:** Prefer `swag`-recognized `validate` constraints (e.g., `required,gte=1` instead of `gt=0`) so runtime validation and OpenAPI schemas stay aligned.

### `internal/<module>/api.go` — Inbound HTTP Adapter
- Register routes in `NewAPI(e *echo.Echo, s *Service) *API` using Echo v5's `*echo.Context` pointer handler signature.
- **RPC-style routing:** Group under `/api/v1/<module>` with `POST` endpoints: `/list`, `/get`, `/create`, `/update`, `/delete`, and `/<action>` for custom operations.
- **Handler flow (strictly thin):**
  1. Bind & structurally validate via `httpx.BindValidate(c, &req)` (backed by `httpx.CustomValidator` + struct `validate` tags).
  2. Call `a.s.<Method>(c.Request().Context(), ...)` (always propagate request context).
  3. On error, return `httpx.HTTPError(err)` (`*errs.ErrorResponse`→its status code, `errs.ErrUnauthorized`→`401`, `errs.ErrForbidden`→`403`, `errs.ErrNotFound`→`404`, `errs.ErrConflict`→`409`, `context.Canceled`→`499`, unexpected→`500` with cause). `jsonErrorHandler` serializes `errs.ErrorResponse`, and `newRequestLogger` logs at `ERROR` (`REQUEST_ERROR`) iff a cause is present (otherwise `INFO`/`REQUEST` with no `error` field).
  4. Return `c.JSON(status, res)` or `c.NoContent(http.StatusNoContent)`.
- **Forbidden in `api.go`:** SQL/`pgx`, business rules, string normalization, semantic validation, direct `Repo`/`Adapter` calls.
- **Swagger comments:** Every handler MUST have complete swaggo comments (`@Summary`, `@Description`, `@ID`, `@Tags`, `@Produce`, `@Success`, `@Failure`, `@Router`, plus `@Accept`/`@Param` for request bodies). Reference `models.*` for payloads/responses and `errs.ErrorResponse` for error responses.

### `internal/<module>/service*.go` — Business Logic
- Use `service.go` for a single service; add `service_<name>.go` when splitting multiple services in one module.
- Owns domain rules, orchestration, input normalization (e.g., `strings.TrimSpace`), and semantic validation.
- **Validation errors:** Use `errs.NewValidationErrors()`, accumulate via `.AddField(field, msg)` / `.AddMessage(msg)`, check `.HasErrors()`, and return the `*errs.ErrorResponse`.
- **Other errors:** Reuse `pkg/errs` sentinels (`errs.ErrUnauthorized`, `errs.ErrForbidden`, `errs.ErrNotFound`, `errs.ErrConflict`, `errs.ErrNilRequest`) or `*errs.ErrorResponse` constructors (`errs.NewNotFound`, `errs.NewConflict`, `errs.NewBadRequest`, `errs.NewError`, etc., attaching an underlying error via `.WithCause(err)` only when it should be logged at `ERROR`). Define module-level sentinel errors only when `pkg/errs` does not fit.
- **Ports:** Define narrow interfaces in `service*.go` and accept them in `NewService(...)`. Never depend on concrete `Repo` or `Adapter` types.

### `internal/<module>/repo.go` — Outbound PostgreSQL Adapter
- Accepts `*pgxpool.Pool` in `NewRepo(pool *pgxpool.Pool) *Repo`.
- Share column lists in a package constant (e.g., `todoColumns`) so `SELECT`/`RETURNING` queries and `scan<Entity>` stay in sync.
- Always `defer rows.Close()`, check and return `rows.Err()`, and map `pgx.ErrNoRows` and `tag.RowsAffected() == 0` to `errs.ErrNotFound`.
- Forbidden: `echo`, input validation, business rules, calling `Service`.

### `internal/<module>/adapter*.go` — Outbound External Service Adapter
- Implements a port interface defined in `service*.go`.
- Translates between `internal/models` / `pkg/errs` and either a reusable `pkg/<client>` wrapper or (for single-module use) a direct third-party SDK.
- Forbidden: `echo`, `pgx`/SQL, business rules, calling `Service`.

### `internal/app/init.go` — Composition Root
- Invoked exclusively by `cmd/server/main.go`.
- Initializes bootstrap logger, config (`config.New`), configured logger, DB pool (`db.Pool`), Echo instance (validator via `httpx.NewValidator()`, `jsonErrorHandler`, middleware stack, `/`, `/healthz`, `/readyz`, optional `/swagger*` gated by `SWAGGER_ENABLED`), and wires each module (`NewRepo`/`NewAdapter` → `NewService` → `NewAPI`).
- Hosts top-level Swagger 2.0 metadata on `Init()` (`@title`, `@version`, `@description`, `@license.name`, `@BasePath /api/v1`, per-module `@tag.name`/`@tag.description`). Omit `@host` and `@schemes` so Swagger UI targets the serving origin.
- Forbidden: business logic.

### `pkg/config/` — Configuration Contract
- Precedence (lowest → highest): `env-default` struct tags → `config.yaml` → `.env` (loaded via `godotenv`, never overwrites OS env) → OS environment variables.
- Mark secret fields with `json:"-"` so debug config logging never leaks credentials.
- Whenever config fields change, keep `config.yaml.defaults` and `.env.example` synchronized (neither reference file is loaded at runtime).

---

## 5. Execution Playbooks

### Adding a New Business Module (`internal/<module>/`)
1. If PostgreSQL-backed, create migrations via `make db-migrate-create NAME=<name>` in `db/migrations/` (never run migrations from Go app code).
2. Add shared entities and request/response DTOs in `internal/models/<module>.go` (stdlib only).
3. Create `internal/<module>/service.go` (and `service_<name>.go` if needed) with port interfaces and business logic.
4. Create `internal/<module>/service_test.go` with hand-written fakes achieving `100.0%` coverage of every function in `service*.go`.
5. Create `internal/<module>/repo.go` and/or `internal/<module>/adapter*.go` (plus `pkg/<client>/` only if reusable or wrapping adds value).
6. Create `internal/<module>/api.go` with thin Echo handlers and complete swaggo comments (`errs.ErrorResponse` for failures).
7. Wire `Repo`/`Adapter` → `Service` → `API` in `internal/app/init.go` and add `@tag.name` / `@tag.description` to `Init()`.
8. Add APIHydra integration tests under `int-tests/<module>/` (`defaults.yaml` + numbered `*-steps.yaml`, mirroring `int-tests/todos/`).
9. Run `make swag-v1`, then `make pre-commit` (plus `make int-tests` against PostgreSQL, and `make deps && make deps-audit` if `go.mod` changed).

### Adding a Configuration Option
1. Add the field with `json`, `yaml`, `env`, `env-default` (if applicable), and `env-description` tags to `pkg/config/config.go` (use `json:"-"` for secrets).
2. Update `config.yaml.defaults` and `.env.example` (and `README.md` if documenting options).
3. Run `make linter-dotenv` (if `.env*` edited) and `make pre-commit`.

---

## 6. Unit Testing Rules

- **Mandatory 100.0% coverage scope:** Every function in `internal/<module>/service*.go` MUST have `100.0%` test coverage (enforced by `make cover`). Place tests in `internal/<module>/service*_test.go`.
- **Optional test scope:** Unit tests for `api.go`, `repo.go`, `adapter*.go`, and `pkg/` are optional (do not add boilerplate tests unless requested or adding non-trivial logic in `pkg/`).
- **Test doubles:** Write small hand-written fakes in `service*_test.go` matching `fakeTodoRepository` in `internal/todos/service_test.go`. Do NOT use `mockgen` or reflection-based mock frameworks.
- **Assertions:** Use `testify/assert` and `testify/require`. Use `t.Context()` for test contexts and `errors.AsType[T]` / `require.ErrorIs` for error checks.
- **Required test coverage per service method:**
  1. Semantic validation / invalid input rejection (assert fakes were not called; assert `*errs.ErrorResponse` status code and field/message payloads).
  2. Normalization and happy-path delegation (verify caller's input struct wasn't unexpectedly mutated if passed by value, and verify normalized payload sent to fake).
  3. Error propagation (`errs.ErrNotFound` and unexpected dependency errors).
- **Pure 3rd-party helpers & 100% coverage:** If a pure library call inside `service*.go` has an unreachable error branch or requires deterministic output in tests, inject a small function field (e.g., `newID func() string`) rather than leaving uncovered branches.
- **Mandatory test linter rules:** Call `t.Parallel()` at the start of every test and subtest (`paralleltest`, `tparallel`), call `t.Helper()` in test helpers (`thelper`), and declare package-level sentinel errors instead of inline `errors.New(...)` (`err113`).

### Integration Testing (`int-tests/` with APIHydra)

End-to-end HTTP integration tests live in `int-tests/` and are executed with [APIHydra (`apih`)](https://github.com/divilla/apihydra) via `make int-tests`. Inspect `int-tests/root.yaml`, `int-tests/health-steps.yaml`, and `int-tests/todos/` as the canonical reference implementation before adding tests for a new module.

- **Stage & directory layout:** `int-tests/root.yaml` (`kind: root`) defines Stage 0 shared defaults (`base_url`, `Accept`, `timeout`, `retries`, cookie policy). Stage 0 `*-steps.yaml` files (health/readiness probes and any future shared auth/session bootstrap) execute and join before Stage 1 module directories (`int-tests/<module>/`) start.
- **Defaults inheritance:** Defaults cascade `root.yaml` → `<module>/defaults.yaml` → `spec.defaults` → `request.defaults`. Each module's `defaults.yaml` (`kind: defaults`) sets `base_path: /api/v1/<module>`, merges `Content-Type: application/json`, and sets `disable_cookies` as appropriate (leave `base_path` unset in `root.yaml` so Stage 0 root probes work).
- **Ordering & parallelism:** In default mode (`-p 1`), numbered `*-steps.yaml` files within a module directory (`01-crud-steps.yaml`, `02-errors-steps.yaml`) run serially in ascending filename order, while sibling module directories at Stage 1 run concurrently. Never introduce cross-module dependencies between concurrent sibling directories.
- **Self-contained scenarios:** Every steps file MUST create its own test records, assert `expected_status`, `expected_types`, and projected `expected_body` (extra response fields are ignored by APIHydra projection), and delete any records it created so runs remain repeatable on both empty and seeded databases.
- **Variables & captures:** APIHydra's store is run-wide and write-once. Prefix `vars` and `capture` keys by `<module>_<scenario>_*` to avoid collisions, quote numeric/boolean-looking `vars` as YAML strings, and use `$name` for full JSON values vs. `${name}` inside JSON strings.
- **Response body constraint & debugging:** `apih` runs `jq` against non-empty response bodies, so steps should target JSON or empty-body (`204`/`HEAD`) endpoints. Flip `debug: true` temporarily on a step to inspect the raw `curl` command and step JSON, and revert it to `false`/omitted before committing.

---

## 7. Coding & Linting Rules (`.golangci.yml`)

Follow these rules proactively so `make pre-commit` passes on the first run:

| Area | Enforced Rules |
| :--- | :--- |
| **Formatting** | Always run `make format` (`go fix ./...` + `golangci-lint fmt`: `gci`, `gofumpt` with grouped params, `goimports`). |
| **Whitespace** | `wsl_v5` (allow first-in-block, no whole-block, `branch-max-lines: 2`), `nlreturn` (blank line before `return` when preceded by other statements), `whitespace`. |
| **Errors** | Static sentinel errors (`err113`), wrap with `%w` and check with `errors.Is`/`errors.As`/`errors.AsType` (`errorlint`), check all returned errors, type assertions, and blank assignments (`errcheck`). |
| **Logging & literals** | Use `zerolog`—never `fmt.Print*`, `print`, or `println` (`forbidigo`). Extract magic numbers to named constants (`mnd`). Extract strings repeated ≥5 times outside tests (`goconst`). |
| **Globals & `init`** | No package globals except `Err*` sentinels (`gochecknoglobals`). No `init()` functions (`gochecknoinits`). |
| **Context, HTTP & SQL** | `context.Context` as first parameter (`revive`), propagate context on HTTP requests (`noctx`), close HTTP response bodies (`bodyclose`), close SQL rows (`sqlclosecheck`), check `rows.Err()` (`rowserrcheck`). |
| **Comments & directives** | End comments with periods outside `internal/` (`godot` is excluded in `internal/` only). Comment blank imports outside `main`/`_test.go` (`revive`). Use `//nolint:<linter> // <reason>` only when unavoidable (`nolintlint`). No `TODO`/`FIXME` left behind (`godox`). US English spelling (`misspell`). |
| **Complexity & duplication** | `funlen` (max 65 lines / 40 statements), `gocyclo` (10), `cyclop`, `gocognit` (15), `nestif` (4), `dupl` (threshold 100), `exhaustive` (switch statements on enums). |
| **Generated files** | NEVER hand-edit `docs/docs.go`, `docs/swagger.json`, or `docs/swagger.yaml` — regenerate with `make swag-v1`. |

---

## 8. Quality Gates & `Makefile` Commands

ALWAYS invoke `Makefile` targets instead of calling `go`, `golangci-lint`, `swag`, `govulncheck`, or `migrate` directly.

### Mandatory Post-Edit Gate

Run after every Go code edit; a task is NOT complete until this exits `0`:

```bash
make pre-commit
```

Executes in order: `format` (`go fix`, `golangci-lint fmt`) → `linter-golangci` (`golangci-lint run`) → `test` (`go test -race -covermode atomic ./internal/... ./pkg/...`) → `cover` (verifies `100.0%` on every function in every `internal/<module>/service*.go`).

### Conditional Gates

| Trigger | Command(s) | Requirement |
| :--- | :--- | :--- |
| Edited `api.go`, `internal/models/`, `pkg/errs/error_response.go`, or `internal/app/init.go` Swagger comments | `make swag-v1` | Run **before** `make pre-commit`. Uses `--parseInternal` (not `--parseDependency`) to keep `models.*` / `errs.*` schema names clean. |
| Changed `go.mod`, `go.sum`, or third-party imports | `make deps` && `make deps-audit` | Runs `go mod tidy && go mod verify` and `govulncheck ./...`. |
| Edited `.env` or `.env.*` | `make linter-dotenv` | Runs `dotenv-linter check -r .`. |
| Edited HTTP routes, handlers, DTOs, repos, middleware, or `int-tests/` YAML | `make int-tests` | Runs APIHydra (`apih`) against PostgreSQL; reuses a running server or starts/stops `./cmd/server` temporarily and prints `apih` output. |

### Operational Targets (Reference)

- `make run` — run `./cmd/server` (`CGO_ENABLED=0`).
- `make int-tests` — run APIHydra integration tests (`APIH_TARGET=...`, `APIH_FLAGS=...` optional).
- `make fix-diff` — preview `go fix` suggestions without editing files.
- `make compose-up` / `make compose-up-all` / `make compose-down` / `make docker-rm-volume` — Docker Compose lifecycle.
- `make db-create` / `make db-migrate-create NAME=<name>` / `make db-migrate-up` / `make db-migrate-down` / `make db-seed` — database & migration management.
- `make bin-deps` — install required Go CLI tools (`golangci-lint`, `govulncheck`, `swag`, `migrate`, `apih`).
- `make help` — list all targets.
