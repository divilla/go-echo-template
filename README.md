# go-echo-template

RPC-style HTTP API template built with Go, Echo v5, pgx/v5, and zerolog. See [ARCHITECTURE.md](ARCHITECTURE.md) for architecture conventions and quality gates.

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
| `log_level` | `LOG_LEVEL` | `info` | Application log level |
| `pg_conn` | `PG_CONN` | *(none)* | PostgreSQL connection string (omitted from JSON/config debug logs) |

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
