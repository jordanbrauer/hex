---
title: Build a model-first app
summary: "Generate a model with hex make model, lay out domain and infrastructure packages, wire the catalog and dispatcher, and project one set of actions onto HTTP/OpenAPI, Lua/REPL, CLI, MCP, and a docs API tab."
aliases: [model first guide, model guide, models guide, model actions guide, projections guide, model walkthrough]
tags: [guides, model]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Build a model-first app

A hex **Model** is an ordinary Go struct with declarative tags in its own domain
package. It owns identity, fields, relations, validation, lifecycle hooks, and a
repository port. **Actions** are operations over the model — the default
`index`, `show`, `store`, `update`, `destroy` plus custom Go actions — and HTTP,
Lua/REPL, CLI, and MCP are **projections** over the same action dispatcher.

This guide takes one model from `hex make model` through raw SQL persistence,
catalog registration, and every surface. `examples/widgets/` is the complete,
runnable version of the HTTP/OpenAPI and Lua/REPL walkthrough; `examples/parity/`
is the canonical typical-app fixture with every projection wired together. The
CLI and MCP projections are package-only and wired the same way from the app
provider. The
reference pages hold the exact APIs: [[Model]], [[Model HTTP and OpenAPI]],
[[Model Lua projection]], [[Model MCP projection]], and [[Model CLI projection]].

## Know the boundaries

```text
domain/widget/          Widget struct + tags, hooks, custom actions, Repository port
infrastructure/sqlite/  WidgetRepository implementing the port (+ model.Transactor)
database/migrations/    raw SQL up/down files, generated once and hand-editable
database/factories/     typed WidgetFactory (gofakeit defaults, states, Count/Make/Create)
database/seeders/       WidgetSeeder + DatabaseSeeder composing child seeders
app/command/seed.go     seed command resolving the repository and running DatabaseSeeder
app/provider/models.go  model.Define[widget.Widget](...) + repository/hooks wiring
app/provider/*.go       shared dispatcher + surface adapters (HTTP, Lua, …)
```

- `domain/widget` imports only `hex/model`, `hex/errors`, and the standard
  library. It never imports SQL, HTTP, Lua, MCP, CLI, the container, or
  infrastructure.
- `infrastructure/sqlite` imports the domain package and implements its
  `Repository` port. The domain never imports infrastructure.
- `app/provider/models.go` registers the model definition in the catalog.
  Providers own wiring; model packages are not providers by default.
- Surfaces resolve the same `*model.Catalog` (bound as `"models"`) and shared
  `*model.Dispatcher`. Validation, policy, hooks, transactions, and errors stay
  in the model action pipeline — no surface reimplements action logic.

## Generate a model

Run `hex make model` inside an existing hex project (it needs `go.mod` and
`app/boot.go`). It emits the domain model and port, a raw SQL migration pair,
the catalog provider and boot registration, and (optionally) a SQL adapter:

```bash
hex make model widget \
  --field name:string:required,min=2 \
  --field price_cents:int:min=0 \
  --field 'status:string:required,oneof=draft published' \
  --adapter sqlite
```

```text
→ /path/to/widgets/domain/widget/widget.go
→ /path/to/widgets/domain/widget/repository.go
→ /path/to/widgets/database/migrations/20261217001100_create_widgets.up.sql
→ /path/to/widgets/database/migrations/20261217001100_create_widgets.down.sql
→ /path/to/widgets/infrastructure/sqlite/widget_repository.go
→ /path/to/widgets/app/provider/models.go
→ /path/to/widgets/app/boot.go (added provider.Models)
```

Declare fields with repeatable `--field name:type[:rules]` flags (`string`,
`int`, `int64`, `float64`, `bool`, `time`, `bytes`, suffix `?` for nullable) and
relations with repeatable `--relation field:kind[:target[:pivot]]` flags
(`belongs_to`, `has_many`, `many_to_many`). `--table` overrides the plural
snake_case table name, `--migration=false` skips the SQL pair, `--adapter
sqlite|postgres` adds a CRUD adapter, and `--dry-run`/`--format json` preview
the plan. See [[hex make]] for the full flag table.

The generated model is ordinary editable Go source. Add tags, hooks, and custom
actions as the domain grows:

```go
// Package widget contains the Widget model and its persistence port.
package widget

import "time"

// Widget is a hex model persisted in the widgets table.
type Widget struct {
	ID         string    `model:"primary" httpx:"id" lua:"id" db:"id"`
	Name       string    `httpx:"name" lua:"name" db:"name" validate:"required,min=2"`
	PriceCents int       `httpx:"price_cents" lua:"price_cents" db:"price_cents" validate:"min=0"`
	Status     string    `httpx:"status" lua:"status" db:"status" validate:"required,oneof=draft published"`
	Secret     string    `httpx:"-" lua:"-" db:"secret"`
	CreatedAt  time.Time `model:"readonly" httpx:"created_at" lua:"created_at" db:"created_at"`
	UpdatedAt  time.Time `model:"readonly" httpx:"updated_at" lua:"updated_at" db:"updated_at"`
}
```

Notice what is **not** there: no descriptor file and no `json`/`yaml`/`toml`
tags. `model.Define[T]()` reflects the struct and its tags once into an immutable
schema. Surface tags name and hide fields per surface (`httpx`, `lua`, `cli`,
`db`); `model:"-"` hides a field from the model entirely; `model:"transient"`
keeps a field in model/surface output but out of persistence; `model:"readonly"`
marks server-managed fields. `validate` rules build `hex/validate` (zog) schemas
and run through the dispatcher before persistence.

IDs are declarative: exactly one field is tagged `model:"primary"` and must be a
string or integer type. Naming follows Laravel conventions through `hex/str`:
`Widget` becomes package `widget`, table/collection `widgets`; `BlogPost`
becomes `blog_posts`; foreign keys are singular snake_case (`customer_id`);
many-to-many pivots are singular alphabetical pairs (`post_tag`). See [[Model]]
for field/relation rules and options.

## Keep the hexagon and migrate with raw SQL

The domain owns the port:

```go
package widget

import (
	"context"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// ErrNotFound is returned when a Widget row does not exist.
var ErrNotFound = hexerrors.New(hexerrors.CodeNotFound, "widget not found")

// Repository is the persistence port for Widget models. Infrastructure
// adapters implement it; the domain package never imports them.
type Repository interface {
	Query(ctx context.Context) model.Query[Widget]
	Create(ctx context.Context, input Widget) (Widget, error)
	Update(ctx context.Context, id string, input Widget) (Widget, error)
	Delete(ctx context.Context, id string) error
}
```

The generated migration is standalone raw SQL, never executed by reflecting a
model:

```sql
-- 20261217001100_create_widgets.up.sql
-- Generated by `hex make model Widget`. Raw SQL, hand-editable.

CREATE TABLE IF NOT EXISTS widgets (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    price_cents INTEGER NOT NULL,
    status TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

Edit the SQL by hand as the schema evolves. `infrastructure/sqlite/` (or
`infrastructure/postgres/`) implements the repository port: reads delegate to
`hex/model/sql` (`modelsql`) for filters, sorts, paging, counts, and relation
includes, writes use the model's `db` tags, and the adapter implements
`model.Transactor` so write actions and their reads run in one transaction.
`hex make adapter <domain> --dialect sqlite|postgres` scaffolds an adapter for an
existing domain. See [[Database]] and [[Database and migrations]].

## Register the catalog, dispatcher, and surfaces

The generator writes `app/provider/models.go` (a plain `*modelprovider.Provider`
returning `model.Define[T]()`) and adds `provider.Models()` to `app/boot.go`.
Register the definition with its repository, hooks, and custom actions; options
are only for customization tags cannot express. `examples/widgets` wraps the
generated provider so its Boot step can build the modelsql-backed repository
from the opened database and register the definitions:

```go
func Models() *ModelsProvider {
	return &ModelsProvider{Provider: &modelprovider.Provider{}}
}

func (p *ModelsProvider) Boot(_ context.Context, app provider.Application) error {
	db, err := container.Make[*sql.DB](app, "db")
	if err != nil {
		return err
	}

	repo, err := sqlite.NewWidgetRepository(db)
	if err != nil {
		return err
	}

	return p.Catalog().Register(
		model.Define[widget.Widget](
			model.WithRepository(repo),
			model.WithHooks(widget.Hooks(time.Now, p.emit)),
			widget.PublishAction(repo, time.Now),
		),
		// hex:models
	)
}
```

`hex/model/provider` reflects and validates definitions in `Register` (bad
models fail Bootstrap) and binds `*model.Catalog` as `"models"`. Plugin or domain
providers can add models through `modelprovider.Contribute(defs...)`, whose
`Boot` appends to the same catalog.

Bind one shared dispatcher and let every projection use it:

```go
func (*DispatcherProvider) Register(app provider.Application) error {
	app.Singleton("model_dispatcher", func(c *container.Container) (any, error) {
		catalog, err := container.Make[*model.Catalog](c, "models")
		if err != nil {
			return nil, err
		}

		return model.NewDispatcher(catalog)
	})

	return nil
}
```

Boot order matters: database opens and migrates before the models provider
constructs the modelsql repository and registers the catalog, and surface
providers boot after the catalog, repository, and dispatcher exist. `examples/widgets/app/boot.go` is the worked
order:

```go
return kernel.Register(
	provider.Config(),
	provider.Log(),
	provider.Lua(),
	provider.Database(),
	provider.Models(),
	provider.Dispatcher(),
	provider.ModelLua(),
	provider.Web(),
	provider.ModelHTTP(),
	// hex:providers
)
```

## Project actions onto HTTP and OpenAPI

`hex/model/http` (package `modelhttp`) builds Echo v5 routes and a programmatic
OpenAPI 3.1 document from the catalog. There is no Huma, no DTO framework, and
no generated Go DTOs. Mount it on the app's `*web.Server` from a provider's Boot:

```go
adapter, err := modelhttp.New(catalog, modelhttp.Options{
	Dispatcher:  dispatcher,
	Title:       "Widgets Model API",
	Version:     "1.0.0",
	Description: "Programmatic OpenAPI 3.1 from the Widget model metadata.",
})
if err != nil {
	return err
}

if err := adapter.Mount(server); err != nil {
	return err
}
```

Default actions become `GET /widgets` (index), `GET /widgets/:id` (show),
`POST /widgets` (store, `201`), `PATCH /widgets/:id` (update), and
`DELETE /widgets/:id` (destroy, `204`); custom `publish` becomes
`POST /widgets/publish`. Request binding uses `httpx` tags (`id`, `name`,
`price_cents`, `status`), query `limit`/`offset`, allowlisted
`filter.<query>`, `sort`, and `include` parameters for index (returning a
`model.Page[T]` envelope), and custom action location prefixes (`query:`,
`header:`, `path:`, `body:`). Validation failures
return `422 application/problem+json` with `model`, `action`, and structured
`fields`; typed errors map to RFC 9457 problem responses. Raw Echo routes and
middleware coexist on the same server; `hex make controller` remains the escape
hatch for endpoints outside the model projection.

The spec is served at `/openapi.json` by default (`SpecPath: "-"` disables it).
To give a docs site an API tab, commit or export that document into the docs
content tree and set:

```toml
[api]
spec = "openapi.json"
```

`hex gen docs` then exports `/api` and `/api/openapi.json`; the site renders it
client-side through its own Scalar bundle. See [[Model HTTP and OpenAPI]] and
[[Site engine]].

## Project actions onto Lua/REPL

`hex/model/lua/provider` installs one Lua module per model on the shared
`*lua.Environment` during Boot and renders each module's Teal stub. The module
is named after the collection (`widgets`) and actions become snake_case
functions returning `(value, err)`:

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

`<app> repl --mode teal` and `<app> run script.tl` see the same module with the
Teal types installed; manual framework and application module descriptors keep
coexisting. Because model definitions are schema-only without a repository, the
app's `gen lua` catalogue can render model stubs without opening a database. See
[[Model Lua projection]], [[Lua bindings]], and [[REPL]].

## Project actions onto CLI and MCP

Both projections are package-only and use the same shared dispatcher:

- **CLI** (`hex/model/cli`, package `modelcli`): `modelcli.Mount(root, catalog,
  opts)` adds a command group per model (`widgets index`, `widgets show <id>`,
  `widgets store --name …`, `widgets publish --channel email`, …) with flags
  derived from `cli` surface tags, JSON output using `cli` visibility, and
  model/action error context. Hand-written Cobra commands and `.hex/command`
  Lua plugins keep working; a colliding command name fails before any group is
  added. See [[Model CLI projection]].
- **MCP** (`hex/model/mcp`, package `modelmcp`): `modelmcp.New(catalog, opts)`
  followed by `adapter.Mount(mcpServer)` registers selected actions as tools on
  the app's existing `hex/mcp` server with default names `<model>_<action>`
  (`widget_store`, `widget_publish`, …). Input schemas come from `httpx` and
  `validate` tags, not `json` tags; reads are annotated read-only and destroy
  destructive. Tool failures arrive as recoverable MCP tool errors, not
  transport failures. Custom and site MCP tools/resources remain untouched. See
  [[Model MCP projection]] and [[MCP]].

## Hooks, transactions, policy, and errors

The dispatcher pipeline is:

```text
resolve model/action -> coerce input -> validate -> policy check
  -> begin transaction (write actions only)
  -> before_create / before_update / before_destroy / before_action
  -> repository persistence
  -> after_create / after_update / after_destroy / after_action
  -> commit
  -> after_commit (or after_rollback on failure)
```

- Validation runs **before** `BEGIN`; invalid input never opens a transaction.
- Write actions are transactional when the repository implements
  `model.Transactor`; reads and repositories without `Transactor` run in
  autocommit mode. Custom actions can opt out with
  `model.Transactional(false)`.
- Hooks inside the transaction must stay fast and local — no HTTP/LLM/queue/email.
  Put side effects and events in `AfterCommit`; use `AfterRollback` for
  compensating cleanup. `examples/widgets/domain/widget/hooks.go` stamps
  timestamps in `BeforeCreate`/`BeforeUpdate` and emits events from
  `AfterCommit`/`AfterRollback`.
- `WithPolicy` attaches an authorization seam called after validation and before
  the transaction; `PolicyRequest` carries model, action, kind, and input but no
  principal. Principal/auth enforcement stays separate: install a
  `hex/auth` `Authorizer` in context and use `hex/model/authz` to map model
  actions to collection/named abilities, with resource ownership checked by
  resource-loading controllers or `authhttp.Can` guards. See
  [[Model authorization]] and [[Auth]].
- `*model.Error` wraps `hex/errors`, carries `Model()`, `Action()`, `Fields()`,
  and `Data()`, and maps consistently to each surface's error shape.

`examples/widgets/domain/widget/actions.go` shows a transactional custom `publish`
action that updates several widgets; a missing or already-published widget
returns `404`/`409` and rolls the whole batch back. Its `hooks.go` shows
after-commit events outside the transaction. See [[Model]] for hook, transaction,
and policy details, and [[Validation]] and [[Policy]] for the underlying
packages.

## Seed with factories and seeders

Deterministic fixture data is app-owned Go under `database/factories` and
`database/seeders`; hex ships no factory/seeder runtime package. A typed
`WidgetFactory` uses a seeded `*gofakeit.Faker` for defaults, exposes
`Definition()`, `State`/named states, `Count(n)`, `Make()`, and `Create(ctx)`
through the domain repository port (`WithWidgetCreate` injects a custom create
func). States override generated fields, and `Make()` fills a unique sequence ID
only when it is still empty:

```go
factory := factories.NewWidgetFactory(repo, factories.WithWidgetSeed(42))
made := factory.Count(2).Draft().Make()
created, err := factory.Published().Create(ctx)
```

Seeders expose `Run(ctx, deps)` and compose through `DatabaseSeeder`, which
calls child seeders explicitly. The app's `seed` command is wired above the
`// hex:commands` marker in `app/command/root.go`; after Bootstrap has migrated,
it resolves the repository from the container and runs `DatabaseSeeder`. No
provider seeds on boot. Tests invoke the same factories and seeders directly
against their migrated test database for deterministic fixtures. See
"Seed with factories and seeders" in [[Database and migrations]] and
`examples/widgets/database`. `hex make factory widget` scaffolds the typed
factory and `hex make seeder widget` scaffolds a seeder registered in
`DatabaseSeeder`.

## Models versus scripts, mixins, and views

Keep the layers distinct:

- **Models** own domain data and operations. They are not templates or scripts.
- **Lua scripts and app modules** (`<app> run`, REPL input, `.hex/command`
  plugins) call modules such as the model projection; template scripts
  (`hex/view/lua`, `.lua`/`.tl`/`.fnl` beside templates) and **Pug mixins** are
  rendering helpers in a scoped environment. They are not a second model layer
  and cannot `require` the app's Lua environment. See [[Lua plugins]],
  [[Template scripts]], and [[Lua template scripts]].
- **Views and docs** (`hex/view`, `hex/site`) render data. Models/actions feed
  controllers/adapters; views turn data into HTML/fragments/assets, and the docs
  profile builds the documentation site. Rendering never becomes a model/domain
  layer. See [[Views]] and [[Site engine]].

## Try the vertical slice

`examples/widgets` is a self-contained consumer module with its own `Widget`
model, port, SQLite adapter, migration, catalog/dispatcher wiring, HTTP/OpenAPI
projection, Lua/REPL projection, and tests.

```bash
cd examples/widgets
go test ./...
```

Serve it and exercise the action flow (run the server in one terminal):

```bash
go run . serve
```

```bash
curl -s -X POST http://127.0.0.1:8080/widgets \
  -H 'content-type: application/json' \
  -d '{"id":"w1","name":"Sprocket","price_cents":1200,"status":"draft"}'

curl -s http://127.0.0.1:8080/widgets/w1
curl -s http://127.0.0.1:8080/openapi.json

curl -s -X POST http://127.0.0.1:8080/widgets/publish \
  -H 'content-type: application/json' \
  -d '{"widget_ids":["w1"],"channel":"email"}'
```

`examples/widgets` uses `:memory:` SQLite (`config/database.toml`), so the
database is process-local: `go run . seed` runs the same app-owned seeder as
tests but its rows disappear when that process exits and do not appear in a
separate `go run . serve`. Point `database.dsn` at a persistent file (for
example `./data/widgets.db`) when you want seeded rows to survive between
processes; tests seed in-process through the same factory/seeder code.

The widgets example owns no framework code: the `Widget` model lives in
`examples/widgets/domain/widget`, not in `github.com/jordanbrauer/hex`. See
`examples/widgets/README.md` for the route, validation, hook, and error walkthrough
and [[Model]] for the full schema and action contract.

## Canonical parity fixture

`examples/parity/` is the full typical-app fixture: layered config with user
overrides and source prefixes, SQLite migrations, factories and seeders, model
CRUD with allowlisted filters/sort/pagination/relations, policy and hooks,
session auth and CSRF, cache, local-disk uploads, a queued job, cron, events,
and HTTP/OpenAPI, Lua, CLI, MCP, and REPL surfaces. Its `go test ./...` suite
covers each surface in-process and skips the browser smoke when no Chrome-family
browser is installed unless `HEX_REQUIRE_BROWSER=1` is set.

```bash
cd examples/parity
go run . seed
go run . serve
go test ./...
```

See `examples/parity/README.md` for seeded accounts, run commands, and the env
vars used to isolate tests.

## References

- [[Model]] — schema, tags, naming, actions, hooks, transactions, policy,
  errors, and the dispatcher.
- [[Model HTTP and OpenAPI]] — Echo adapter, routes, problem+json, programmatic
  OpenAPI 3.1.
- [[Model Lua projection]] — generated modules, records, Teal stubs, provider.
- [[Model CLI projection]] — Cobra command groups, flags, JSON output.
- [[Model MCP projection]] — model-action tools on `hex/mcp`.
- [[hex make]] — `hex make model`, domains, adapters, controllers, migrations.
- [[Database and migrations]] — raw SQL migrations, adapters, and ports.
- [[Validation]], [[Policy]] — the libraries behind validation and policy.
- ADR-0029 (`docs/adr/0029-model-and-operation-architecture.md`), ADR-0030,
  ADR-0031, ADR-0032, ADR-0033.
