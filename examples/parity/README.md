# parity — canonical typical-app fixture

A self-contained hex application covering the typical production path without
external services: config layering, SQLite migrations, seeders and factories,
models with validation, policy, hooks and relations, session auth, CSRF,
cache, local-disk uploads, a queued job, cron, events, the HTTP/OpenAPI/Lua/
CLI/MCP model projections, the REPL, and a real-browser smoke test.

The `Project` and `Task` models live in `domain/work`; the authenticated
`User` model lives in `domain/user`. Persistence uses raw SQL migrations and
SQLite repositories under `infrastructure/sqlite`.

## Run

```sh
cd examples/parity

go run . seed       # seed admin/editor users, projects, and tasks
go run . serve      # http://127.0.0.1:8080 and /openapi.json, /mcp
go run . repl       # Teal REPL with projects and tasks modules
go run . run script.tl
go run . projects index
go test ./...
```

Seeded accounts: `admin@parity.test` / `parity-secret` (admin role) and
`editor@parity.test` / `editor-secret` (editor role).

The default SQLite database uses the framework's per-app state path, so a
separate `seed` and `serve` process share data. Tests isolate every run with
`PARITY_DATABASE_DSN` and temp directories for the disks and user config.

## Config layering

Config sources load in order: framework defaults under the `hex` source, app
files under `app`, then optional overrides from `PARITY_USER_CONFIG_DIR` (or
`<user config dir>/parity`). Environment bindings live in `config/env.yaml`:

| Key | Environment variable |
| --- | --- |
| `app.greeting` | `PARITY_GREETING` |
| `database.dsn` | `PARITY_DATABASE_DSN` |
| `server.address` | `PARITY_SERVER_ADDRESS` |
| `disk.disks.local.root` | `PARITY_STORAGE_ROOT` |
| `disk.disks.uploads.root` | `PARITY_UPLOAD_ROOT` |

## Surfaces and fixtures

- HTTP pages: `/` home, `/login` form, `/me`, `/api/greeting` (rate-limited),
  `/api/stats` (cached), `/api/projects/{id}/report` (dispatches a queued
  report job), `/api/uploads` (local disk).
- Model HTTP/OpenAPI: `/projects`, `/tasks`, `/openapi.json`.
- Model CLI: `projects` and `tasks` command groups.
- Model Lua/REPL: `require("projects")` and `require("tasks")` plus Teal stubs.
- MCP: `project_*` and `task_*` tools over `/mcp` (stateless JSON-RPC,
  CSRF-exempt, run under the system admin principal).
- Events: model commit/rollback hooks, `report.generated`, and
  `cron.heartbeat`.

The browser test skips when no Chrome-family browser is available; set
`HEX_REQUIRE_BROWSER=1` to make availability mandatory.
