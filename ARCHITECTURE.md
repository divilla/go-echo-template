# ARCHITECTURE.md

Engineering guide and quality gates for coding agents working in `github.com/divilla/go-echo-template`.

**Stack:** Echo v5 (`github.com/labstack/echo/v5`) · pgx/v5 (`pgxpool`) · zerolog · cleanenv · validator/v10 · echo-swagger/v2

## 1. Repository Layout

```text
cmd/server/main.go        # Thin entrypoint calling app.Init()
internal/app/             # Composition root: bootstrap, DI wiring, Echo setup, validator, error handler
  ├── init.go             # Bootstrap, Echo setup, Swagger metadata & /swagger/* routes, module wiring
  └── validator.go        # CustomValidator wrapping validator/v10
internal/models/          # Shared entities, request/response DTOs (json/validate/Swagger tags), ErrorResponse
internal/<module>/        # Business module directly under internal/ (reference: internal/todos/)
  ├── api.go              # HTTP transport (Echo handlers + Swagger comments)
  ├── service*.go         # 1..n services (service.go, service_<name>.go): business logic & port interfaces
  ├── service*_test.go    # Unit tests for service*.go (hand-written fakes; 100% coverage required)
  ├── repo.go             # PostgreSQL persistence adapter using pgxpool
  └── adapter*.go         # External service adapter (replaces or complements repo.go; wraps pkg/<client>)
pkg/                      # Reusable infra helpers, shared errors, and external-library wrappers
  ├── config/             # Environment/YAML config loading
  ├── db/                 # PostgreSQL pgxpool initialization
  ├── errs/               # Shared sentinel errors and error constructors
  ├── httpx/              # Echo binding/validation and error-to-HTTP helpers
  └── logger/             # zerolog setup
docs/                     # Generated Swagger files (docs.go, swagger.json, swagger.yaml) — do not hand-edit
db/migrations/            # golang-migrate SQL migrations (*.up.sql / *.down.sql)
db/sql/                   # Manual SQL initialization scripts
config.yaml               # Local YAML config file (gitignored; copy from config.yaml.defaults)
config.yaml.defaults      # Reference listing all YAML config options and defaults (not loaded at runtime)
.env.example              # Template listing all env config options (not loaded at runtime; copy to .env)
```

## 2. Architecture & Layer Boundaries

- **Reference module:** Follow `internal/todos/` when adding or modifying modules.
- **Module placement:** Place business modules directly under `internal/<module>/` (e.g., `internal/billing/`, never `internal/modules/<module>/`).
- **Package & file boundaries:** Each module is a single Go package (`package <module>`). Layers share a package and call each other directly; boundaries below are file-level conventions (not enforced by `depguard`). Include only the files a module needs.

### Layer Dependency Matrix

| Layer / Package | Allowed Dependencies | Forbidden |
| :--- | :--- | :--- |
| `internal/<module>/api.go` | stdlib, `internal/models`, `pkg/httpx`, `echo`, module `service` | `pgx`/SQL, business logic, normalization/semantic validation, direct `Repo`/`Adapter` calls |
| `internal/<module>/service*.go` | stdlib, `internal/models`, `pkg/errs`, non-HTTP/DB `pkg/*`, sibling services | `echo`, HTTP status codes, `pgx`/SQL, external SDKs, importing other modules |
| `internal/<module>/repo.go` | stdlib, `internal/models`, `pkg/errs`, `pgx`/`pgxpool` | `echo`, input validation, business rules |
| `internal/<module>/adapter*.go` | stdlib, `internal/models`, `pkg/errs`, `pkg/<client>` | `echo`, `pgx`/SQL, business rules |
| `internal/app/` | `internal/*`, `pkg/*`, framework/infra packages | business logic |
| `internal/models/` | stdlib (leaf package) | business modules, `internal/app`, `echo`, DB drivers |
| `pkg/` | stdlib, third-party, sibling `pkg/*` | `internal/...` |

### Module Layers (`internal/<module>/`)

- **`api.go` — HTTP Transport**
  - Register routes in `NewAPI` with one thin handler per endpoint using Echo v5's `*echo.Context` pointer signature.
  - **Routing:** RPC-style `POST` endpoints under `/api/v1/<module>`: `/list`, `/get`, `/create`, `/update`, `/delete`, and `/<action>` for custom operations.
  - **Request flow:** Bind & structurally validate via `pkg/httpx.BindValidate` (backed by `CustomValidator` + struct `validate` tags) → call service → map errors via `pkg/httpx.HTTPError` (`ErrValidation`→`400`, `ErrNotFound`→`404`, unexpected→`500`) → let `jsonErrorHandler` log and return `models.ErrorResponse`.
  - **Swagger:** Every handler requires complete swaggo comments (`@Summary`, `@Description`, `@ID`, `@Tags`, `@Produce`, `@Success`, `@Failure`, `@Router`, plus `@Accept`/`@Param` for request bodies) with explicit response descriptions referencing `models.*` and `models.ErrorResponse`.
- **`service*.go` — Business Logic (1..n services)**
  - Use `service.go` for one service; add `service_<name>.go` for multiple. Owns domain rules, orchestration, normalization (e.g., `strings.TrimSpace`), and semantic validation (e.g., `errs.NewValidation(...)`).
  - Define narrow port interfaces (e.g., `Repository`) in `service*.go`; depend on interfaces, never concrete `Repo` or `Adapter` types.
  - Reuse `pkg/errs` (`ErrValidation`, `ErrNotFound`, `ErrNilRequest`, `NewValidation`) and wrap context with `%w` (`errors.Is`/`errors.As`). Add module-level sentinel errors only when `pkg/errs` does not fit.
  - **Cross-module calls:** Never import another module. Define a narrow consumer interface in the caller's `service*.go` (using `internal/models` and `pkg/errs`), inject the implementing service in `internal/app/init.go`, keep runtime dependencies acyclic, and never touch another module's `api`, `repo`, or `adapter`.
- **`repo.go` — PostgreSQL Persistence**
  - Executes queries via `*pgxpool.Pool` and scans rows via `scan<Entity>` helpers. Share column lists in a package constant (e.g., `todoColumns`) to keep queries and scan order in sync.
  - Always `defer rows.Close()`, return `rows.Err()`, and map `pgx.ErrNoRows` and `tag.RowsAffected() == 0` to `errs.ErrNotFound`.
- **`adapter*.go` — External Integrations**
  - Replaces or complements `repo.go` for third-party APIs/services. Implements a `service*.go` port interface and translates between `internal/models`/`pkg/errs` and a reusable `pkg/<client>` wrapper.

### Shared & Entrypoint Packages

- **`internal/app/`:** Composition root invoked by `cmd/server/main.go`. Initializes logger, config, DB pool, and Echo (middleware, `CustomValidator`, `jsonErrorHandler`, `/healthz`, `/readyz`, optional `/swagger*` gated by `SWAGGER_ENABLED`), and wires each module's `Repo`/`Adapter`, `Service`(s), and `API`. Hosts top-level Swagger 2.0 metadata on `Init()` (`@title`, `@version`, `@description`, `@license.name`, `@BasePath /api/v1`, per-module `@tag.name`/`@tag.description`); omit `@host` and `@schemes` so Swagger UI targets the serving origin.
- **`internal/models/`:** Shared domain entities, request DTOs (`json`, `validate`, and Swagger `format`/`minLength`/`example` tags), and `ErrorResponse`. Prefer `swag`-recognized `validate` constraints (e.g., `required,gte=1` rather than `gt=0`) so runtime validation and generated OpenAPI schemas stay aligned.
- **`pkg/`:** Reusable infrastructure helpers (`errs`, `httpx`) and thin external wrappers (`config`, `db`, `logger`, external clients consumed by module `adapter*.go`). Configuration follows the override sequence `APP_DEFAULTS` → `config.yaml` → `.env` → `ENV_VARS`; keep `config.yaml.defaults` and `.env.example` updated whenever config options change (neither reference file is loaded at runtime).

## 3. Unit Testing

- **Coverage scope:** Only `internal/<module>/service*.go` requires **100% unit test coverage** (enforced by `make cover`); place tests in `internal/<module>/service*_test.go`. Unit tests for `api.go`, `repo.go`, and `adapter*.go` are not required; `pkg/` tests are optional.
- **Test doubles & assertions:** Write small hand-written fakes in `service*_test.go` (matching `fakeTodoRepository` in `internal/todos/service_test.go`; do not use `mockgen`). Use `testify/assert` and `testify/require`.
- **Required cases per service:**
  1. Semantic validation / invalid input rejection (assert the fake was not called).
  2. Normalization and happy-path delegation.
  3. Error propagation (`errs.ErrNotFound` and dependency errors).
- **Linter rules in tests:** Call `t.Parallel()` at the start of every test and subtest (`paralleltest`), `t.Helper()` in test helpers (`thelper`), and define package-level sentinel errors rather than inline `errors.New(...)` (`err113`).

## 4. Coding & Linting Conventions (`.golangci.yml`)

| Area | Rules |
| :--- | :--- |
| **Formatting** | Format via `make format` (`go fix`, `golangci-lint fmt`: `gci`, `gofmt`, `gofumpt` with grouped params, `goimports`). |
| **Whitespace** | Follow `wsl_v5` and `nlreturn` (blank line before `return` when preceded by other statements). |
| **Errors** | Static sentinels (`err113`), `%w` / `errors.Is` / `errors.As` (`errorlint`), check all errors/type assertions/blanks (`errcheck`). |
| **Logging & constants** | Use `zerolog`; never `fmt.Print*`/`print`/`println` (`forbidigo`). Extract magic numbers into constants (`mnd`). |
| **Globals & `init`** | Avoid package globals aside from `Err*` sentinels (`gochecknoglobals`) and `init()` functions (`gochecknoinits`). |
| **Context & HTTP** | `context.Context` first param (`revive`), propagate context on HTTP requests (`noctx`), close response bodies (`bodyclose`). |
| **Imports & `//nolint`** | Comment blank imports outside `main`/`_test.go` (`revive`). Use `//nolint` only when unavoidable, with linter name and reason (`nolintlint`). |
| **Complexity limits** | `funlen` (65 lines / 40 statements), `gocyclo` (10), `gocognit` (15), `nestif` (4). |
| **Generated files** | Never hand-edit `docs/docs.go`, `docs/swagger.json`, or `docs/swagger.yaml` — regenerate with `make swag-v1`. |

## 5. Quality Gates & `Makefile` Commands

Always invoke `Makefile` targets instead of calling underlying binaries directly.

### Mandatory Post-Edit Gate

Run after every code edit; do not consider a task complete until this exits `0`:

```bash
make pre-commit
```

Runs in sequence: `format` (`go fix`, `golangci-lint fmt`) → `linter-golangci` (`golangci-lint run`) → `test` (`go test -race` on `./internal/... ./pkg/...`) → `cover` (enforces `100.0%` on every function in `internal/<module>/service*.go`).

### Conditional Gates

| Trigger | Command(s) | Notes |
| :--- | :--- | :--- |
| Edited `api.go`, `internal/models/`, or `internal/app/init.go` Swagger comments | `make swag-v1` | Run **before** `make pre-commit`. Uses `--parseInternal` (not `--parseDependency`) to keep `models.*` schema names clean. |
| Changed `go.mod`, `go.sum`, or third-party imports | `make deps`, `make deps-audit` | Runs `go mod tidy && go mod verify` and `govulncheck ./...`. |
| Edited `.env` or `.env.*` | `make linter-dotenv` | Runs `dotenv-linter check -r .`. |

### Other Useful Targets

- `make fix-diff` — preview `go fix` suggestions without modifying files.
- `make run` — tidy deps, regenerate Swagger docs, and run `./cmd/server`.
- `make db-create` / `make db-migrate-create NAME=<name>` / `make db-migrate-up` / `make db-migrate-down` / `make db-seed` — create DB, manage SQL migrations in `db/migrations/` (run via `Makefile` only, never from Go app code), and seed demo data.
- `make help` — list all targets.
