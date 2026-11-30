# AGENTS.md

Instructions and quality gates for coding agents working in `github.com/divilla/go-echo-template`.

## 1. Project Overview & Layout

Go HTTP API template built with **Echo v5** (`github.com/labstack/echo/v5`), **pgx/v5** (`pgxpool`), **zerolog**, **cleanenv**, **validator/v10**, and **echo-swagger/v2**.

```text
cmd/server/main.go        # Thin entrypoint calling app.Init()
internal/app/init.go      # App bootstrap, Echo setup, Swagger metadata & /swagger/* route, feature wiring
internal/app/migrate.go   # Optional startup DB migrations (compiled with `-tags migrate`)
internal/models/          # Shared domain entities, request/response DTOs, and ErrorResponse
internal/<feature>/       # Feature slice (reference implementation: internal/todos/)
  ├── api.go              # HTTP transport layer (Echo handlers + Swagger comments)
  ├── service.go          # Business logic, normalization, validation, Repository interface, sentinel errors
  ├── service_test.go     # Unit tests for service.go ONLY (using hand-written fakes)
  └── repo.go             # PostgreSQL persistence using pgxpool
pkg/                      # Reusable infrastructure helpers (config, db, logger)
docs/                     # Generated Swagger files (docs.go, swagger.json, swagger.yaml) — DO NOT edit by hand
migrations/               # golang-migrate SQL migration files (*.up.sql / *.down.sql)
db/sql/                   # Manual SQL initialization scripts
config/                   # Environment config files (gitignored)
```

---

## 2. Feature Layer Rules (`internal/<feature>/`)

Follow `internal/todos/` as the canonical reference when adding or modifying features.

### `api.go` — HTTP Transport Layer
- **Scope**: Bind request payloads, call `Service`, translate domain errors to `echo.NewHTTPError`, and write responses.
- **Route convention**: Use **RPC-style `POST` endpoints** grouped under `/api/v1/<feature>`:
  - `POST /api/v1/<feature>/list`
  - `POST /api/v1/<feature>/get`
  - `POST /api/v1/<feature>/create`
  - `POST /api/v1/<feature>/update`
  - `POST /api/v1/<feature>/delete`
  - Custom actions also use `POST /api/v1/<feature>/<action>`.
- **Echo v5 signature**: Handlers take `*echo.Context` (pointer), not the Echo v4 interface.
- **Error mapping**: Translate domain sentinel errors in a local helper (e.g., `ErrInvalidInput` -> `400`, `ErrNotFound` -> `404`), and pass unexpected errors through so `jsonErrorHandler` in `internal/app/init.go` handles logging and JSON formatting (`models.ErrorResponse`).
- **Swagger comments**: Every handler MUST have complete swaggo annotations (`@Summary`, `@Description`, `@Tags`, `@Accept`, `@Produce`, `@Param`, `@Success`, `@Failure`, `@Router`) referencing `models.*` structs and `models.ErrorResponse`.
- **Forbidden**: No business logic, no input normalization/validation, and no `pgx` or SQL imports.
- **Wiring**: Register each new feature's `Repo`, `Service`, and `API` in `internal/app/init.go`.

### `service.go` — Business Logic Layer
- **Scope**: Business rules, input normalization (e.g., `strings.TrimSpace`), and struct validation via `validator.New(validator.WithRequiredStructEnabled())`.
- **Contracts & errors**:
  - Define the narrow `Repository` interface consumed by `Service` in `service.go`.
  - Define package-level static sentinel errors (e.g., `ErrInvalidInput`, `ErrNotFound`).
  - Wrap errors with `%w` (`fmt.Errorf("%w: %w", ErrInvalidInput, err)`) so callers can inspect them with `errors.Is` / `errors.As`.
- **Forbidden**: No `echo` imports, no HTTP status codes, and no `pgx`/SQL imports.

### `repo.go` — Persistence Layer
- **Scope**: PostgreSQL queries via `*pgxpool.Pool` and row scanning (`scan<Entity>`).
- **Rules**:
  - Always `defer rows.Close()` and return `rows.Err()` after iterating rows.
  - Translate `pgx.ErrNoRows` and `tag.RowsAffected() == 0` into the package's domain `ErrNotFound`.
  - Share column lists via a package constant (e.g., `const todoColumns = ...`) to keep queries and scan order in sync.
- **Forbidden**: No `echo` imports, no input validation, and no business rules.

### `internal/models/`
- Store shared domain structs, request DTOs with `json` and `validate` tags, and shared response shapes like `models.ErrorResponse`.

---

## 3. Unit Testing Rules

- **Unit test `service.go` ONLY**: Write unit tests in `internal/<feature>/service_test.go`. Do **not** write unit tests for `api.go` or `repo.go`.
- **Use hand-written fakes**: Implement small fake structs satisfying the `Repository` interface directly in `service_test.go` (matching `fakeTodoRepository` in `internal/todos/service_test.go`). Do **not** use `mockgen`.
- **Assertions**: Use `github.com/stretchr/testify/assert` and `github.com/stretchr/testify/require`.
- **Required coverage per service**:
  1. Validation / invalid input rejection (assert the fake repository was not called).
  2. Normalization and happy-path delegation to the repository.
  3. Error propagation (`ErrNotFound` and repository/DB errors).
- **Linter compliance in tests**:
  - Call `t.Parallel()` at the start of every test (`paralleltest`).
  - Call `t.Helper()` in test helper functions (`thelper`).
  - Define static package-level sentinel errors for test failures rather than inline `errors.New(...)` (`err113`).

---

## 4. Coding & Linting Conventions (`.golangci.yml`)

This repository enforces a strict `.golangci.yml` (v2). Keep these rules in mind while writing code:

- **Formatting**: `gofumpt` (with grouped params) and `gci` (`-s standard -s default`). Always format via `make format`.
- **Whitespace**: Follow `wsl_v5` and `nlreturn` (keep a blank line before `return` when preceded by other statements).
- **Errors**: Use static sentinel errors (`err113`) and `%w` / `errors.Is` / `errors.As` (`errorlint`). Check all errors including type assertions and blank assignments (`errcheck`).
- **Logging**: Use `zerolog`; never use `fmt.Print*`, `print`, or `println` (`forbidigo`).
- **Constants**: Extract magic numbers into named constants (`mnd`).
- **Context**: `context.Context` must always be the first function parameter (`revive`).
- **Blank imports**: Add an explanatory comment on blank imports outside `main`/`_test.go` (`revive`).
- **Complexity limits**: `funlen` (65 lines / 40 statements), `gocyclo` (10), `gocognit` (15), `nestif` (4).
- **No `//nolint` shortcuts**: Only use `//nolint` when genuinely unavoidable, and always specify the linter name and reason (`nolintlint`).
- **Generated files**: Never hand-edit `docs/docs.go`, `docs/swagger.json`, or `docs/swagger.yaml` — regenerate them with `make swag-v1`.

---

## 5. Mandatory Gates & Post-Edit Commands

Always invoke the `Makefile` targets rather than calling underlying binaries directly so flags and environment loading stay consistent.

### Always Run After Every Code Edit

Run the combined gate command (or each target in order):

```bash
make pre-commit
```

This runs the three mandatory gates in sequence:
1. `make format` — runs `go fix ./...`, `gofumpt -l -w .`, and `gci write . --skip-generated -s standard -s default`.
2. `make linter-golangci` — runs `golangci-lint run` using `.golangci.yml`.
3. `make test` — runs `go test -v -race -covermode atomic -coverprofile=coverage.txt ./internal/... ./pkg/...`.

Do not consider a coding task complete until `make pre-commit` exits with status `0`.

### Conditional Gates (Run When Relevant Files Change)

| Trigger | Command(s) to Run | Notes |
| :--- | :--- | :--- |
| Edited `api.go`, `internal/models/`, or `internal/app/init.go` Swagger comments | `make swag-v1` | Run **before** `make pre-commit` so generated `docs/` stays in sync and compiles cleanly. |
| Changed `go.mod`, `go.sum`, or added/removed third-party imports | `make deps` and `make deps-audit` | Runs `go mod tidy && go mod verify` and `govulncheck ./...`. |
| Edited `.env` or any `.env.*` file | `make linter-dotenv` | Runs `dotenv-linter check -r .`. |

### Other Useful `Makefile` Targets
- `make fix-diff` — preview `go fix` suggestions without modifying files.
- `make run` — tidy deps, regenerate Swagger docs, and run `./cmd/server` with `-tags migrate`.
- `make migrate-create <name>` / `make migrate-up` / `make migrate-down` — create and apply SQL migrations in `migrations/`.
- `make help` — list all available targets.
