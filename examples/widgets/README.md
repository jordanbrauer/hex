# widgets — a consumer model vertical slice

A self-contained hex application that owns its own **Model**, persistence
port, SQLite adapter, raw SQL migration, model catalog registration, HTTP /
OpenAPI projection, and Lua / REPL projection. The framework ships the model
runtime, adapters, and generators — never an application model type. The
`Widget` model lives here in `domain/widget`, not in `github.com/jordanbrauer/hex`.

The scaffold started from the real generator:

```sh
hex make model widget \
  --field name:string:required,min=2 \
  --field price_cents:int:min=0 \
  --field 'status:string:required,oneof=draft published' \
  --field secret:string \
  --adapter sqlite
```

That produced `domain/widget/widget.go`, `domain/widget/repository.go`,
`infrastructure/sqlite/widget_repository.go`, the raw SQL migration pair, and
`app/provider/models.go` with the `// hex:models` marker. The generated files
remain ordinary editable application source: this example adds surface and
`query` tags, hooks, and a custom action.

## Run

```sh
cd examples/widgets

go run . serve      # HTTP API + /openapi.json on http://127.0.0.1:8080
go run . repl       # Teal REPL with the generated `widgets` module (:help, Ctrl+O, Ctrl+B)
go run . run script.tl
go run . seed       # run DatabaseSeeder in this process (in-memory DB is not shared)
go test ./...
```

The example boots with an in-memory SQLite database and one pooled connection
(`config/database.toml`), so every run starts from the migrated schema and the
tests stay hermetic with no files or network. Because `:memory:` is
process-local, `go run . seed` writes rows only for that process; they do not
persist into a separate `go run . serve`. Point `database.dsn` at a file (for
example `./data/widgets.db`) when you want seeded data to survive between
processes.

Try the action flow:

```sh
curl -s -X POST http://127.0.0.1:8080/widgets \
  -H 'content-type: application/json' \
  -d '{"id":"w1","name":"Sprocket","price_cents":1200,"status":"draft"}'

curl -s http://127.0.0.1:8080/widgets/w1
curl -s 'http://127.0.0.1:8080/widgets?filter.status=draft&sort=-price_cents&limit=1'
curl -s http://127.0.0.1:8080/openapi.json

curl -s -X POST http://127.0.0.1:8080/widgets/publish \
  -H 'content-type: application/json' \
  -d '{"widget_ids":["w1"],"channel":"email"}'
```

## Hexagonal layout

```text
domain/widget/
  widget.go         Widget struct + model/httpx/lua/query/db/validate tags
  repository.go     Repository persistence port (Query(ctx) + Create/Update/Delete)
  hooks.go          BeforeCreate/BeforeUpdate timestamps + after-commit events
  actions.go        PublishInput/PublishOutput + custom `publish` action
infrastructure/sqlite/
  widget_repository.go  modelsql-backed adapter implementing the port and model.Transactor
database/
  migrations.go     //go:embed of migrations/*.sql
  migrations/       generated raw SQL up/down migration
  factories/        typed widget factory (gofakeit defaults, states, Count/Make/Create)
  seeders/          WidgetSeeder + DatabaseSeeder composing child seeders
app/provider/
  models.go         model.Define[widget.Widget](...) catalog + modelsql repository binding
  dispatcher.go     shared *model.Dispatcher binding used by every surface
  http.go           mounts model HTTP routes + programmatic /openapi.json
  lua.go            installs the widgets Lua module + Teal stub
  repl.go           wires hex/repl/provider (booted last for catalog/hooks)
  database.go       opens SQLite and applies the raw migration in Boot
  config.go         layers framework + app TOML/CUE config
  web.go            Echo server provider
  log.go            log config provider
app/command/
  root.go           serve, repl, run, seed, version commands
  seed.go           resolves widget_repository and runs DatabaseSeeder after boot migrations
```

Rules that keep the hexagon intact:

- **Domain owns the model and port.** `domain/widget` imports only
  `hex/model`, `hex/errors`, and the standard library. It never imports SQL,
  HTTP, Lua, the container, or infrastructure.
- **Infrastructure owns persistence.** `infrastructure/sqlite` implements the
  domain `Repository` port and `model.Transactor`; reads delegate to
  `hex/model/sql` (`modelsql`) while writes use raw SQL through the active
  transaction. The domain never imports it.
- **Providers own wiring.** `app/provider/models.go` constructs the
  modelsql-backed repository from the opened `*sql.DB` and registers
  `model.Define[widget.Widget]()` with the repository, hooks, and custom action
  during Boot. `app/boot.go` lists provider registration order.
- **Raw SQL migrations are standalone.** `database/migrations/*.sql` is
  hand-editable SQL applied at boot; migration execution never reflects the
  model.
- **Surfaces are projections.** HTTP/OpenAPI and Lua/REPL both resolve the same
  `*model.Catalog` and the same `*model.Dispatcher`. Validation, hooks,
  transactions, and errors stay in the model action pipeline — no surface
  reimplements action logic.

The dependency direction is:

```text
app/provider -> domain/widget + infrastructure/sqlite
infrastructure/sqlite -> domain/widget (port)
domain/widget -> hex/model only
model/http, model/lua -> shared model.Dispatcher (never app code)
```

## Actions and routes

`model.Define[widget.Widget]()` enables the default actions (`index`, `show`,
`store`, `update`, `destroy`) plus the custom `publish` action:

| Action | HTTP route | Lua (`widgets`) | Notes |
|---|---|---|---|
| `index` | `GET /widgets` | `widgets.index(query?)` | `Page[T]`; `limit`/`offset`, query-tag-allowlisted `filter.<query>`/`sort`, relation `include` |
| `show` | `GET /widgets/:id` | `widgets.show(id)` | 404 problem when missing |
| `store` | `POST /widgets` | `widgets.store(input)` | 201, validation before transaction |
| `update` | `PATCH /widgets/:id` | `widgets.update(id, input)` | preserves `created_at` |
| `destroy` | `DELETE /widgets/:id` | `widgets.destroy(id)` | 204 or 404 |
| `publish` | `POST /widgets/publish` | `widgets.publish(input)` | custom transactional batch action |

`Widget`'s `query` tags allowlist `name`, `price_cents`, and `status` for
`filter.<query>` and `sort` parameters (and the OpenAPI query schema).

`GET /openapi.json` is generated programmatically from cached model metadata
(OpenAPI 3.1, no Huma, no generated DTOs). It documents every route,
`Widget`/`WidgetInput`/`PublishInput`/`PublishOutput` schemas, validation
constraints, hidden fields (`secret` is omitted from HTTP and Lua surfaces),
and RFC 9457 `Problem`/`FieldError` error responses.

In Teal/Lua:

```lua
local widgets = require("widgets")

local widget, err = widgets.store({
  id = "w1",
  name = "Sprocket",
  price_cents = 1200,
  status = "draft",
})
assert(err == nil, tostring(err))

local published, err = widgets.publish({
  widget_ids = {"w1"},
  channel = "email",
})
assert(err == nil, tostring(err))
```

## Validation, errors, hooks, and transactions

- **Validation runs before persistence.** `name` is required and at least 2
  characters; `price_cents` must be `>= 0`; `status` must be `draft` or
  `published`. Invalid HTTP input returns `422 application/problem+json` with
  `model`, `action`, and structured `fields`; Lua returns `(nil, err)` with the
  same model/action context.
- **Writes are transactional.** `store`, `update`, `destroy`, and `publish`
  run in a SQLite transaction opened by `WidgetRepository.Begin` (implementing
  `model.Transactor`). `publish` updates widgets in a loop; if a later widget
  is missing (`404`) or already published (`409`), the whole batch rolls back.
- **Hooks around the transaction.** `BeforeCreate`/`BeforeUpdate` stamp
  `created_at`/`updated_at` inside the transaction. `AfterCommit` emits
  `widget.committed` and `AfterRollback` emits `widget.rolled_back` outside it,
  so side effects subscribe to the app event bus instead of holding the
  transaction open.

## Factories, seeders, and deterministic test data

Seed data is ordinary app-owned Go code, not framework runtime magic.
`database/factories` holds the typed `WidgetFactory`; `database/seeders` holds
concrete seeders with a `Run(ctx, deps)` entry point, composed explicitly by
`DatabaseSeeder`.

```go
factory := factories.NewWidgetFactory(repo, factories.WithWidgetSeed(42))

made := factory.Count(2).Draft().Make()               // unpersisted values
created, err := factory.Published().Create(ctx)       // persisted via widget.Repository
```

- `Definition()` generates defaults with a seeded `*gofakeit.Faker`
  (`github.com/brianvoe/gofakeit/v7`); the default seed is fixed, and
  `WithWidgetSeed(seed)` or `WithWidgetFaker(faker)` overrides it.
- `State(mutators...)` and named states (`Draft()`, `Published()`) override
  generated fields; explicit IDs and timestamps are preserved, while empty IDs
  get a unique sequence value (`widget-<seed>-<n>`) and zero timestamps are
  stamped on `Make()`.
- `Count(n)` controls how many values `Make()` builds and `Create(ctx)`
  persists through the domain repository (`WithWidgetCreate(create)` injects a
  custom create func). The ID sequence is per factory instance, so repeated
  factory runs with the same seed against a persistent database reuse IDs;
  pass a distinct `WithWidgetSeed` or explicit IDs for persistent data.
- `WidgetSeeder` uses the factory to create two drafts and one published
  widget; `DatabaseSeeder.Run(ctx, deps)` calls it explicitly. The `seed`
  command is wired above `// hex:commands` in `app/command/root.go`; the app is
  bootstrapped (and migrated) before commands run, then `seed` resolves the
  `widget_repository` binding and runs `DatabaseSeeder`. Booting never seeds
  automatically, and `:memory:` SQLite does not carry seeded rows across
  separate `seed` and `serve` processes.

Tests and fixtures use the same factory/seeder code directly rather than a
test-only copy: `seed_test.go` executes the `seed` command and asserts seeded
rows, `lua_test.go` seeds its REPL fixture through `WidgetFactory`, and the
factory/seeder packages have black-box tests for Definition determinism,
state overrides, Count/Make, unique IDs, repository Create, and injected
create funcs.

## Tests

`go test ./...` boots the consumer app against real in-memory SQLite and
exercises:

- `http_test.go` — `webtest` CRUD/custom action/rollback/validation/error
  flows, filtered/sorted/paginated `Page[T]` reads, RFC 9457 problems,
  post-commit/rollback hook events, and the served OpenAPI 3.1 document.
- `lua_test.go` — the generated `widgets` Lua module, validation/rollback
  errors, Teal stub, `run` command, and Teal REPL invocation through the shared
  dispatcher.
- `model_test.go` — catalog/action metadata, programmatic dispatcher CRUD and
  rollback, and an architecture check that the framework module declares no
  application model types and imports no example domain code.
- `seed_test.go` — the wired `seed` command runs `DatabaseSeeder` after boot
  migrations and persists deterministic widget rows.
- `database/factories` and `database/seeders` — black-box tests for the
  factory API and seeder composition against real SQLite.

Fixtures (JSON request bodies and Lua/Teal scripts) live under `testdata/` and
are embedded with `//go:embed`.
