# go-echo-template

RPC-style HTTP API template built with Go, Echo v5, pgx/v5, and zerolog. See [ARCHITECTURE.md](ARCHITECTURE.md) for architecture conventions and quality gates.

## Quickstart

### Prerequisites

- Go 1.26+
- Docker & Docker Compose (for local PostgreSQL or full stack)
- Dev tools (`make bin-deps` installs `golangci-lint`, `govulncheck`, `swag`, `migrate`, and `apih`)
- `curl`, `jq`, and `git` (used by `apih` when running `make int-tests`)

### Local Setup

```bash
cp .env.example .env       # create local env config (not committed)
make compose-up            # start PostgreSQL
make db-migrate-up         # apply SQL migrations
make db-seed               # optional: seed demo todos
make run                   # start server
```

With `.env` copied from `.env.example`, the server listens on `http://localhost:8080` and Swagger UI is available at `http://localhost:8080/swagger`.

## Docker

```bash
make compose-up            # start PostgreSQL only
make compose-up-all        # build and start both PostgreSQL and the Go API
make compose-down          # stop containers
make docker-rm-volume      # stop containers and remove Docker Compose volumes
```

When starting the full stack on a fresh volume with `make compose-up-all`, run `make db-migrate-up` (and optionally `make db-seed`) before calling `/api/v1/todos/*` endpoints.

## Endpoints

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/` | `GET` | Basic greeting |
| `/healthz` | `GET` | Liveness probe (`200 {"status":"ok"}`) |
| `/readyz` | `GET` | Readiness probe (pings PostgreSQL; `200` or `503`) |
| `/swagger` | `GET` | Redirects (`302`) to `/swagger/index.html` when `SWAGGER_ENABLED=true` |
| `/api/v1/todos/list` | `POST` | List all todos |
| `/api/v1/todos/get` | `POST` | Get todo by ID |
| `/api/v1/todos/create` | `POST` | Create a new todo |
| `/api/v1/todos/update` | `POST` | Update an existing todo |
| `/api/v1/todos/delete` | `POST` | Delete todo by ID |

## Configuration

The server supports configuration via a single root `config.yaml` file, a `.env` file, and OS environment variables. Both `config.yaml` and `.env` are gitignored; example templates are committed to the repository and are **not** loaded automatically at runtime.

### Option 1: `.env` file

Copy `.env.example` to `.env` and adjust values as needed:

```bash
cp .env.example .env
```

`.env` is loaded automatically on startup via `godotenv`. Values already set in the OS environment are never overwritten by `.env`. `.env.example` is only a template and is never read by the application.

### Option 2: Root `config.yaml`

The project uses a single optional `config.yaml` file in the workspace root (rather than environment-specific files in a `config/` directory). Copy `config.yaml.defaults` to `config.yaml` and adjust values as needed:

```bash
cp config.yaml.defaults config.yaml
```

`config.yaml.defaults` lists all available YAML configuration keys along with their default values (leaving settings without a default empty) and should be kept up to date whenever new options are added to `pkg/config`.

### Precedence

Configuration values are resolved from highest to lowest priority:

1. **OS environment variables**
2. **`.env`** (loaded into the environment for keys not already set in the OS)
3. **`config.yaml`** (in the workspace root)
4. **Built-in defaults** (`env-default` struct tags)

### Available Options

| YAML Key | Environment Variable | Default | Description |
| :--- | :--- | :--- | :--- |
| `app_host` | `APP_HOST` | `localhost` | Server hostname |
| `app_port` | `APP_PORT` | `8080` | Server port |
| `http_graceful_timeout_seconds` | `HTTP_GRACEFUL_TIMEOUT_SECONDS` | `10` | Graceful HTTP shutdown timeout in seconds |
| `http_max_body_bytes` | `HTTP_MAX_BODY_BYTES` | `1048576` | Maximum HTTP request body size in bytes (1 MiB) |
| `log_level` | `LOG_LEVEL` | `info` | Application log level |
| `pg_conn` | `PG_CONN` | *(none)* | PostgreSQL connection string (omitted from JSON/config debug logs) |
| `pg_max_conns` | `PG_MAX_CONNS` | `10` | Maximum PostgreSQL connection pool size |
| `pg_max_conn_idle_seconds` | `PG_MAX_CONN_IDLE_SECONDS` | `1800` | Maximum PostgreSQL connection idle time in seconds |
| `pg_max_conn_lifetime_seconds` | `PG_MAX_CONN_LIFETIME_SECONDS` | `3600` | Maximum PostgreSQL connection lifetime in seconds |
| `pg_min_conns` | `PG_MIN_CONNS` | `0` | Minimum PostgreSQL connection pool size |
| `swagger_enabled` | `SWAGGER_ENABLED` | `false` | Enable Swagger UI endpoints (`/swagger/*`) |

### Log Levels

`LOG_LEVEL` / `log_level` is case-insensitive and supports all standard `zerolog` levels:

- `trace`
- `debug`
- `info` *(default; also used as fallback when empty or invalid)*
- `warn`
- `error`
- `fatal`
- `panic`
- `disabled`

When set to `debug` (or `trace`), the server logs the loaded configuration after applying `LOG_LEVEL` (with `pg_conn` excluded via `json:"-"`).

## Database

Database commands read `PG_CONN` from your environment or `.env` (`.env.example` is not loaded automatically):

| Command | Description |
| :--- | :--- |
| `make db-create` | *(Optional)* Creates the database from `PG_CONN` via `db/sql/create.sql` using local `psql` when installed or falling back to the Docker Compose `db` container (skipped if it already exists; Docker Compose also creates `todos` automatically on first boot). |
| `make db-migrate-create NAME=<name>` | Creates a new `<timestamp>_<name>.{up,down}.sql` migration pair in `db/migrations/`. |
| `make db-migrate-up` | Applies all pending SQL migrations in `db/migrations/`. |
| `make db-migrate-down` | Rolls back the latest migration (1 step). |
| `make db-seed` | *(Optional)* Seeds demo data via `db/sql/seed.sql` using local `psql` when installed or falling back to the Docker Compose `db` container (idempotent; run `make db-migrate-up` first). |

Typical local setup:

```bash
make compose-up        # start PostgreSQL
make db-create         # optional if DB already exists
make db-migrate-up     # apply schema migrations
make db-seed           # optional demo data
```

## Integration Tests

HTTP integration tests live in [`int-tests/`](int-tests/) and use [APIHydra (`apih`)](https://github.com/divilla/apihydra). The suite is organized by execution stage and mirrors `internal/<module>/`:

```text
int-tests/
├── root.yaml                  # Stage 0: shared base_url, headers, timeout, retries, cookie policy
├── health-steps.yaml          # Stage 0: /healthz, /readyz, and 404 JSON error probes
└── todos/                     # Stage 1: reference module suite mirroring internal/todos/
    ├── defaults.yaml          # Module defaults (base_path: /api/v1/todos, Content-Type, cookies)
    ├── 01-crud-steps.yaml     # Self-contained create/get/list/update/delete + normalization lifecycle
    └── 02-errors-steps.yaml   # Malformed JSON, validation (400), and not-found (404) contracts
```

With PostgreSQL running and migrations applied (`make compose-up && make db-migrate-up`), run:

```bash
make int-tests
```

`make int-tests` installs `apih` if missing, ensures the server is running and `/readyz` succeeds (reusing an already-running server, or building and starting `./cmd/server` temporarily and stopping it when done), and prints the `apih` output directly.

To run a narrower selection or pass `apih` flags (such as serial mode `-p 0`):

```bash
make int-tests APIH_TARGET=int-tests/todos
make int-tests APIH_TARGET=int-tests/todos/01-crud-steps.yaml:0-1
make int-tests APIH_FLAGS="-p 0"
```
