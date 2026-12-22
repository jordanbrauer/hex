---
title: hex make
summary: "Every hex generator — provider, domain, model, factory, seeder, adapter, controller, middleware, event, listener, job, policy, request, test, command, migration, frontend, docs, lua — with its flags, emitted files, marker wiring, shared dry-run/json output, and the marker-comment contract."
aliases: [hex make command, make, generators, scaffolded code, code generator]
tags: [reference, cli]
verified_until: 2027-06-08
infobox:
  command: "`hex make <generator>`"
  related: "[[CLI]], [[hex init]], [[Providers]], [[Database]], [[Views]], [[Lua bindings]]"
---

# hex make

`hex make` adds code to an **existing** project and wires it in. It finds the
project by walking up from the working directory to `go.mod`, computes import
paths from the module directive, applies the framework's naming conventions, and
inserts the registration line above a marker comment. Hand-authoring the same
code means repeating all four, which is why the generators are the supported
path (`docs/man/hex.1.md`).

Run every generator from anywhere inside the project. Outside one, they fail
before writing:

```bash
hex make provider payments
```

```text
error: go.mod not found (are you inside a hex project?)
```

## Generators

| Generator | Argument | Writes | Wires |
|---|---|---|---|
| `hex make provider` | `<name>` | `app/provider/<snake>.go` | `// hex:providers` in `app/boot.go` |
| `hex make domain` | `<name>` | `domain/<pkg>/{<pkg>,repository,service,errors}.go` | nothing |
| `hex make model` | `<name>` | `domain/<pkg>/{<pkg>,repository}.go`, raw migration pair, `app/provider/models.go`, optional `infrastructure/<dialect>/<pkg>_repository.go` | `// hex:models` in `app/provider/models.go`, `// hex:providers` in `app/boot.go` |
| `hex make factory` | `<name>` (`--model=<model>`) | `database/factories/<snake>_factory.go` | nothing |
| `hex make seeder` | `<name>` | `database/seeders/<snake>_seeder.go`, plus `database/seeders/database_seeder.go` on first use | `// hex:seeders` in `database/seeders/database_seeder.go` |
| `hex make adapter` | `<domain>` | `infrastructure/<dialect>/<domain>_repository.go` | nothing |
| `hex make controller` | `<name>` | `app/controller/<pkg>.go` | `// hex:routes` in `app/provider/routes.go` |
| `hex make middleware` | `<name>` | `app/middleware/<snake>.go` | `// hex:routes` in `app/provider/routes.go` |
| `hex make event` | `<name>` | `app/event/<snake>.go` | nothing |
| `hex make listener` | `<name>` | `app/listener/<snake>.go`, `app/provider/events.go` | `// hex:events` in `app/provider/events.go`, `// hex:providers` in `app/boot.go` |
| `hex make job` | `<name>` | `app/job/<snake>.go` | nothing |
| `hex make policy` | `<name>` | `app/policy/<snake>.go` | nothing |
| `hex make request` | `<name>` | `app/request/<snake>.go` | nothing |
| `hex make test` | `<name>` | `app/<snake>_test.go` | nothing |
| `hex make command` | `<name>` | `app/command/<name>.go` | `// hex:commands` in `app/command/root.go` |
| `hex make command --group` | `<name>` | `app/command/<group>/<name>.go` plus the group's `root.go` | `// hex:commands:<group>`, then `// hex:commands` |
| `hex make auth` | — | auth-safe `domain/user` model, SQL auth repository, `/login`/`/logout`/`/me` controller and routes, `config/auth.toml`, `user create` CLI, key command mount, idempotent `users`/`sessions` migrations | `// hex:providers`, `// hex:commands`, `// hex:models`, `// hex:auth-forms` (frontend) |
| `hex make migration` | `<name>` | `database/migrations/<timestamp>_<name>.{up,down}.sql` | nothing |
| `hex make frontend` | — | the frontend stack (see below) | `// hex:providers` in `app/boot.go` |
| `hex make docs` | — | `docs/wiki/{content,theme,resources,package.json,vite.config.js}` plus a README | a managed `docs-*` recipe block in `justfile`, and the docs outputs in `.gitignore` |
| `hex make lua` | `<package>` | `<package>/lua/…` plus the app catalogue | `// hex:lua-modules`, `// hex:commands`, and with `--provider` `// hex:providers` |

Arguments to the code generators (`provider`, `domain`, `model`, `factory`,
`seeder`, `adapter`, `controller`, `middleware`, `event`, `listener`, `job`,
`policy`, `request`, `test`, `command`, `lua`) must start with a letter, contain only letters,
digits, `-` and `_`, and not be a Go keyword; they become Go identifiers,
package names, and file names. A name the case helpers cannot turn into valid Go — `user:list`,
say — is rejected before anything is written, so a failed run never leaves
unparseable code behind. Grouped commands use the `--group` flag, not a colon:

```bash
hex make command list --group user   # the grouped form
hex make command user:list           # rejected before writing
```

```text
error: invalid command name "user:list": ':' is not a letter, digit, '-' or '_' (for a subcommand of a group, pass --group <group>)
```

## Shared flags

Every generator except `frontend` registers the same three flags through
`generator.AddFlags`:

| Flag | Default | Meaning |
|---|---|---|
| `--dry-run` | `false` | Print the actions without writing any files. |
| `--format` | `text` | `text` or `json`. |
| `--force` | `false` | Overwrite files that already exist. |

Without `--force`, an existing target is an error and nothing about that file
changes:

```bash
hex make provider payments
```

```text
error: refusing to overwrite /path/to/app/provider/payments.go (use --force)
```

Text output names each action on its own line. `→` is a write or a wire, `•` a
skip; `--dry-run` prefixes the kind instead, and appends `/` to a directory:

```text
→ /path/to/quickstart/app/provider/payments.go
→ /path/to/quickstart/app/boot.go (added Payments)
```

```text
would create /path/to/quickstart/app/controller/orders.go
would wire /path/to/quickstart/app/provider/routes.go (added Orders)
```

`--format json` emits one envelope instead, `dry_run` echoing the flag:

```bash
hex make provider analytics --dry-run --format json
```

```json
{
  "dry_run": true,
  "actions": [
    {
      "kind": "create",
      "path": "/path/to/app/provider/analytics.go"
    },
    {
      "kind": "wire",
      "path": "/path/to/app/boot.go",
      "detail": "added Analytics"
    }
  ]
}
```

`kind` is one of `create`, `overwrite`, `wire`, `skip`, `mkdir`; `detail` is
present on `wire` and `skip`. The shape is identical for `hex init` and
`hex publish`, so a tool can consume all three the same way.

## Making a provider

```text
hex make provider <name> [flags]
```

The name becomes a PascalCase type (`Payments`) and a snake_case filename
(`payments.go`). The generated provider embeds `provider.Base`, with empty
`Register` and `Boot` methods to fill in, and is registered above
`// hex:providers`:

```bash
hex make provider payments
```

```text
→ /path/to/app/provider/payments.go
→ /path/to/app/boot.go (added Payments)
```

`app/boot.go` gains `&provider.Payments{},` at the end of the `Register(...)`
list, above the marker. Order in that list is boot order, so move the line if
the provider must boot earlier — the generator always appends.

## Making a domain

```text
hex make domain <name> [flags]
```

Writes four files and wires nothing:

| Path | Contents |
|---|---|
| `domain/<pkg>/<pkg>.go` | The aggregate root and its constructor. |
| `domain/<pkg>/repository.go` | The `Repository` port (`Store`, `Get`, `List`, `Delete`). |
| `domain/<pkg>/service.go` | The `Service` use-cases over the port. |
| `domain/<pkg>/errors.go` | Sentinel errors such as `ErrNotFound`. |

```bash
hex make domain order
```

```text
→ /path/to/domain/order/order.go
→ /path/to/domain/order/repository.go
→ /path/to/domain/order/service.go
→ /path/to/domain/order/errors.go
```

The package depends on no infrastructure — no database, HTTP, or framework
kernel; its `errors.go` uses `hex/errors` for sentinel codes. Infrastructure
implements the port via `hex make adapter`, and the `hex make controller`
handler can take the service as a dependency.

## Making a model

```text
hex make model <name> [flags]

--field stringArray      field declaration name:type[:rules] (repeatable)
--relation stringArray   relation declaration field:kind[:target[:pivot]] (repeatable)
--table string           override the plural snake_case table name
--adapter string         also generate a SQL adapter: sqlite, postgres, or none
--dialect string         SQL dialect for migrations: sqlite or postgres (default sqlite)
--migration              generate raw SQL up/down migrations (default true)
```

`hex make model` is the opinionated, model-aware generator for the hexagonal
layout: it emits the model struct + tags, the repository port, a standalone raw
SQL migration pair, the catalog provider wiring, and (with `--adapter`) a SQL
adapter. It does **not** create a runtime descriptor: the generated
`model.Define[T]()` is reflection-based, and options are only added for
customisation tags cannot express.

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

What each file is:

| Path | Contents |
|---|---|
| `domain/<pkg>/<pkg>.go` | Model struct with `model:"primary"` on `ID`, `db` column tags, `validate` rules, relation tags, and readonly timestamps. |
| `domain/<pkg>/repository.go` | The `Repository` port (`Query(ctx) model.Query[T]`, `Create`, `Update`, `Delete`) and `ErrNotFound`. |
| `database/migrations/<ts>_create_<table>.{up,down}.sql` | Raw SQL, hand-editable, with columns, primary key, timestamps, and foreign keys/pivot tables. Skip with `--migration=false`. |
| `app/provider/models.go` | The app catalog provider, created on first use or updated above `// hex:models`, and registered in `app/boot.go` above `// hex:providers`. |
| `infrastructure/<dialect>/<pkg>_repository.go` | Optional SQL adapter (only with `--adapter sqlite|postgres`): `Query(ctx)` delegates to `hex/model/sql` (`modelsql`) for filters, sorts, paging, counts, and relation includes; writes use goqu and `db` tags; implements `model.Transactor` for transaction routing. |

Field types are `string`, `int`, `int64`, `float64`, `bool`, `time`, and `bytes`;
suffix `?` for a nullable pointer (except bytes). Rules use the model
`validate` tag grammar (`--field email:string:required,email`). Relation kinds
are `belongs_to`, `has_many`, and `many_to_many`; targets are model type names
in sibling `domain/<target>/` packages. `belongs_to` adds the foreign-key field
and column; `many_to_many` adds a pivot table (singular alphabetical by default,
or an explicit pivot). Names follow `hex/str` inflection: package is lower-case
model name, type is PascalCase, tables are plural snake_case, foreign keys are
singular snake_case `_id`.

Target conflicts and marker wiring are preflighted before writing; an invalid
field/relation/rule/dialect or unwireable project leaves the tree untouched.
`--dry-run`, `--force`, and `--format json` follow the shared generator
semantics, and a forced rerun updates catalog/boot wiring without duplicating
entries. The generated model, port, migration, and adapter are ordinary editable
application source; see [[Model]] and [[Build a model-first app]] for the full
tag/action/projection walkthrough.

## Making an adapter

```text
hex make adapter <domain> [flags]

--dialect string   sqlite or postgres (default sqlite)
```

Writes `infrastructure/<dialect>/<domain>_repository.go`: a struct holding a
`*sql.DB`, a constructor, one `panic("not implemented")` stub per port method,
and a compile-time assertion `var _ <domain>.Repository = (*…)(nil)`.

```bash
hex make adapter order --dialect postgres
```

```text
→ /path/to/infrastructure/postgres/order_repository.go
```

An unsupported dialect fails before writing:

```text
error: unsupported dialect "mysql" (want sqlite or postgres)
```

If you extended the domain's `Repository` interface, add the extra methods by
hand — the adapter only stubs the four it scaffolds.

## Making a controller

```text
hex make controller <name> [flags]

--all              full RESTful CRUD (index/show/store/update/destroy)
--actions string   comma-separated subset of those five actions
```

Writes `app/controller/<pkg>.go` with one method per selected action, then wires
routes into `app/provider/routes.go`. By default only `Index` is scaffolded, for
`GET /<name>`:

```bash
hex make controller users
```

```text
→ /path/to/app/controller/users.go
→ /path/to/app/provider/routes.go (promote import example.com/app/app/controller)
→ /path/to/app/provider/routes.go (added Users)
```

Raw Echo controllers are the escape hatch for endpoints outside the model
action projection; CRUD and custom model actions belong in registered models
and the package-only `hex/model/http` adapter (programmatic OpenAPI 3.1, no
Huma, see [[HTTP server]] and ADR-0030). Generated controllers may call
services/models directly, and their raw routes coexist with model HTTP adapter
routes on the same Echo server.

Three details matter:

- **Canonical order wins.** `--actions store,index` emits `Index` then `Store`,
  in the fixed order index, show, store, update, destroy. Duplicates collapse.
- **`--all` beats `--actions`.** Passing both scaffolds the full set.
- **The import is promoted once.** `hex init --web` plants a blank
  `_ ".../app/controller"` import in `routes.go`; the first controller turns it
  into a real import. Later controllers do not touch it again.

```bash
hex make controller users --all
```

```text
→ /path/to/app/controller/users.go
→ /path/to/app/provider/routes.go (added Users)
```

The wiring is a constructor call plus one route per action, inserted above
`// hex:routes`:

```go
users := controller.NewUsers()
e.GET("/users", users.Index)
e.GET("/users/:id", users.Show)
e.POST("/users", users.Store)
e.PUT("/users/:id", users.Update)
e.DELETE("/users/:id", users.Destroy)
```

`hex make controller` requires the routes provider, so the project must have
been scaffolded with `--web`. Without it, the run writes
`app/controller/<pkg>.go` and then fails on the missing routes file, leaving
that file behind:

```text
error: read /path/to/app/provider/routes.go: open /path/to/app/provider/routes.go: no such file or directory
```

Scaffold the routes provider (or the whole project) first, then re-run the
generator.

## Making a middleware

```text
hex make middleware <name>
```

Writes `app/middleware/<snake>.go` with an `echo.MiddlewareFunc` constructor,
adds the `<module>/app/middleware` import to `app/provider/routes.go`, and
wires `e.Use(middleware.<Name>())` above `// hex:routes`:

```bash
hex make middleware request-context
```

```text
→ /path/to/app/middleware/request_context.go
→ /path/to/app/provider/routes.go (import example.com/app/app/middleware)
→ /path/to/app/provider/routes.go (added middleware.RequestContext)
```

The routes preflight runs before the file is written, so a project without
`--web` or a missing marker is refused with nothing left on disk.

## Making events, listeners, and jobs

`hex make event <name>` writes `app/event/<snake>.go`: a PascalCase payload
struct and a `<Name>Name` topic constant with underscores replaced by dots
(`order-placed` -> `order.placed`). It wires nothing.

`hex make listener <name>` writes `app/listener/<snake>.go` and subscribes it
to the same dotted topic with `app.On`. On first use it also creates
`app/provider/events.go` — an `Events` provider with a `// hex:events` marker —
wires `&provider.Events{}` above `// hex:providers` in `app/boot.go`, and calls
the listener from `Events.Register`. Later listeners accumulate above
`// hex:events`:

```bash
hex make listener order-placed
```

```text
→ /path/to/app/listener/order_placed.go
→ /path/to/app/provider/events.go
→ /path/to/app/boot.go (added provider.Events)
```

`hex make job <name>` writes `app/job/<snake>.go`: a `<Name>Payload` struct, a
`<Name>Name` constant, and `Register<Name>(runner *jobs.Runner)` that decodes
the JSON payload into the struct and calls `runner.Register`. There is no
built-in jobs-runner provider seam, so job files are not marker-wired.

## Making policies, requests, and tests

`hex make policy <name>` writes `app/policy/<snake>.go` returning an
`auth.Option` with a named `auth.Define` ability. It targets hex's typed Go
`hex/auth` authorization seam (not Casbin CSV policies) and leaves composition
to the application's `auth.Authorizer`.

`hex make request <name>` writes `app/request/<snake>.go`: a payload struct, a
`validate.Struct(validate.Shape{...})` schema, a `Validate` method returning
`validate.ToError`, and `Bind<Name>(*echo.Context)` to decode and validate a
request. Add fields and rules to the schema; controllers consume the helper.

`hex make test <name>` writes a black-box `app/<snake>_test.go` kernel smoke
test in `package app_test` that boots via `hex.New` + `app.Bootstrap` and
shuts down in `t.Cleanup`.

## Making factories and seeders

```text
hex make factory <name> [--model=<model>] [shared flags]
```

`hex make factory widget` writes `database/factories/widget_factory.go`: a typed
`WidgetFactory` built from the `domain/widget` struct it finds under `domain/`
(or named by `--model=widget`). It exposes `Definition()` with seeded
gofakeit/v7 defaults, `State(mutators...)`, `Count(n)`, `Make()`, and
`Create(ctx)` through `widget.Repository` (override with `WithWidgetCreate`).
Primary keys and readonly timestamps are left zero by `Definition`; `Make`
fills an empty string primary key from the factory's `<model>-<seed>-<n>`
sequence and stamps zero timestamps. The generator does not edit `go.mod`; run
`go mod tidy` after the first factory so `github.com/brianvoe/gofakeit/v7` is
recorded. A missing model is an error and writes nothing.

```text
hex make seeder <name> [shared flags]
```

`hex make seeder widget` writes `database/seeders/widget_seeder.go` with a
`WidgetSeeder` type whose `Run(ctx, deps)` you fill in with repositories and
factories. On first use it also creates `database/seeders/database_seeder.go`
with `Deps`, `DatabaseSeeder`, and the `// hex:seeders` marker; later runs insert
the `WidgetSeeder` call above that marker. If a pre-existing `DatabaseSeeder`
has no marker, the generator refuses before writing any file and tells you to
add it manually.

## Making a command

```text
hex make command <name> [flags]

--group string   parent command group (creates a subcommand)
```

Without `--group`, writes `app/command/<name>.go` and registers the returned
command above `// hex:commands`:

```bash
hex make command migrate
```

```text
→ /path/to/app/command/migrate.go
→ /path/to/app/command/root.go (added Migrate)
```

With `--group`, the command becomes a subcommand of a group. The group's
`root.go` is generated the first time and never overwritten — regenerating it
would erase the subcommand registrations already in it — and the group itself is
wired into the top-level root, import included:

```bash
hex make command create --group user
```

```text
→ /path/to/app/command/user/
→ /path/to/app/command/user/root.go
→ /path/to/app/command/root.go (added user.Root)
→ /path/to/app/command/root.go (import example.com/app/app/command/user)
→ /path/to/app/command/user/create.go
→ /path/to/app/command/user/root.go (added Create)
```

The group's `root.go` carries its own marker, `// hex:commands:<group>`, so a
second subcommand in the same group wires into the right list:

```bash
hex make command delete --group user
```

```text
→ /path/to/app/command/user/delete.go
→ /path/to/app/command/user/root.go (added Delete)
```

> [!WARNING]
> The first command in a new group cannot be previewed with `--dry-run`: the run
> does not write the group's `root.go`, then tries to wire into it.
>
> ```text
> error: wire into /path/to/app/command/user/root.go: read /path/to/app/command/user/root.go: open /path/to/app/command/user/root.go: no such file or directory
> ```
>
> Run it without `--dry-run` first, then preview later subcommands.

## Adding authentication

```text
hex make auth [flags]

--guard string     auth guard: session, basic, or file (default "session")
--rbac             add managed RBAC (authz_rules migration, rbac provider, Authorizer helpers, rbac CLI)
--dialect string   sqlite or postgres (default detected from config)
```

`hex make auth` adds app-owned password authentication to an existing web app
using the same generator engine and marker wiring as the other commands. It
preflights conflicts and markers before writing:

- `domain/user/user.go` — a real `hex/model` `User` with unique `email`,
  `password_hash` hidden from every public surface/serializer
  (`httpx:"-" lua:"-" cli:"-" json:"-" yaml:"-" toml:"-"`), and readonly
  timestamps. There is no roles column; `--rbac` adds managed RBAC instead.
- `app/provider/models.go` (created or wired above `// hex:models`) registers the
  User with `model.WithoutDefaultActions()` so no `/users` routes, MCP tools,
  Lua actions, or CLI model commands are exposed by default.
- `infrastructure/<dialect>/user_auth_repository.go` — a SQL adapter over
  `database/sql` and `hex/hash` implementing `auth.UserProvider[user.User]`
  and `auth.PasswordProvider[user.User]` (`FindByID`, `Authenticate`,
  `SetPasswordHash`) plus `Create`; invalid credentials are generic and
  unknown accounts run a dummy Argon2id verification.
- `database/migrations/` gains one `create_users` pair and, when a database is
  configured, one `create_sessions` pair; reruns keep existing migrations.
- `app/provider/auth.go` wires `hex/auth/provider`, `hex/session/provider`, and
  `hex/crypt/provider` with the repository factory and an example typed
  `Authorizer` bound as `"authz"`. For the session guard, global middleware runs
  session load → optional session guard (Principal/user) → `hex/web/csrf` →
  route guard; `/login` and `/logout` use optional auth and `/me` requires auth.
- `app/controller/auth.go` exposes only `POST /login`, `POST /logout`, and
  `GET /me`, returning only `id` and `email` — no self-registration,
  change-password, or reset UI.
- `config/auth.toml` holds the guard/provider and login throttle settings;
  config defaults are wired into `app/provider/config.go`.
- `app/command/user/create.go` provides `myapp user create --email ...`, reading
  the password from stdin, `--password-stdin`, or a hidden prompt and hashing it
  with `hex/hash`; passwords are never accepted as arguments.
- `app/command/root.go` mounts the user command and
  `cryptprovider.KeyCommand()`, giving the app `myapp key generate`.
- With `--guard file`, `config/users.htpasswd` is generated with mode `0600` and
  an Argon2id entry (the one-time password is printed by the generator), is
  added to `.gitignore`, and works with `--db none` using the local file session
  store. `--guard basic` is stateless HTTP Basic over the SQL repository and
  requires a database; both basic and file guards enforce TLS by default.
- When a frontend is present, layouts already carry the CSRF meta tag and the
  home page gains `/login` and `/logout` forms with hidden `_csrf` fields above
  the `hex:auth-forms` marker, plus the JS/TS HTMX/fetch/XSRF helper.

`--dry-run` previews actions and `--format json` emits the shared action
envelope. See [[Authorize requests with auth]], [[Manage roles with RBAC]],
[[RBAC management]], [[Auth]], and [[Threat model and security checklist]] for
provider ports, custom providers, CSRF contracts, RBAC, and residual risks.

## Making a migration

```text
hex make migration <name> [flags]
```

Writes a `golang-migrate`-compatible pair under `database/migrations/`. The
timestamp is UTC `yyyyMMddHHmmss`, lexically sortable and unique to the second:

```bash
hex make migration create_orders_table
```

```text
→ /path/to/database/migrations/20261208155428_create_orders_table.up.sql
→ /path/to/database/migrations/20261208155428_create_orders_table.down.sql
```

Both stubs always carry a `CREATE TABLE IF NOT EXISTS <table>` /
`DROP TABLE IF EXISTS <table>` pair. The table name comes from the
`create_<table>_table` convention and otherwise falls back to the whole
migration name, so `add_index_to_orders` scaffolds a `CREATE TABLE
add_index_to_orders` you are expected to rewrite.

The DDL is SQLite-flavoured (`INTEGER PRIMARY KEY AUTOINCREMENT`, `TIMESTAMP`)
whatever `--db` the project was scaffolded with: the generator takes no dialect
flag. Rewrite the Postgres stubs to `BIGSERIAL`/`TIMESTAMPTZ` before you run
them. Migrations are embedded by `database/migrations.go` and applied by the
application at boot — see [[Database]].

## Adding a frontend

```text
hex make frontend [flags]

--dir string             project root to write into (default ".")
--styling string         tailwind
--interactivity string   alpine-htmx
--templating string      gohtml (gohtml or jade)
--testing string         vitest
--ts                     TypeScript + Vite build variant
--force                  overwrite existing files
```

`frontend` is the odd one out: it takes no `--dry-run` or `--format`, reports
nothing on success, and writes the same file set `hex init --frontend` does, so
an existing project can adopt it later. Styling, interactivity, and testing
accept `tailwind`, `alpine-htmx`, and `vitest`; templating accepts `gohtml`
(default) or `jade` (Pug/Jade); anything else fails before writing.

The source tree is collocated under `web/`, and the build writes `dist/web`,
which the web provider mounts under `/assets`:

| Files | js | ts |
|---|---|---|
| `web/package.json`, `web/biome.json`, `web/vitest.config.js` | yes | yes |
| `web/resources/css/app.css` | yes | yes |
| `web/resources/js/app.js`, `web/resources/js/csrf.js` | yes | never |
| `web/views/layouts/main.gotmpl`, `web/views/pages/home.gotmpl`, `web/views/views.go` (gohtml default); with `--templating jade`: `web/views/layouts/main.pug`, `web/views/pages/home.pug`, `web/views/partials/greeting.pug` | yes | yes |
| `web/public/.gitkeep` | yes | yes |
| `web/tsconfig.json`, `web/vite.config.js`, `web/resources/js/app.ts`, `web/resources/js/csrf.ts` | never | yes |
| `app/provider/view.go`, `app/provider/disk.go`, `app/provider/frontend.go`, `app/controller/home.go` | yes | yes |
| `config/disk.toml` | yes | yes |

`app/provider/frontend.go` holds the two hooks the web provider uses:
`assetsFromDisk` builds the asset set from the `disk.web` disk (rooted at
`dist/web` in `config/disk.toml`) and `publicFiles` serves `web/public` at `/`
through `web.Static`. The generated layout references built files with
`asset "css/app.css"`, never a hard-coded `/css`, `/js`, or `/vendor` URL.
`web/views/views.go` uses `//go:embed all:*`, so templates and optional
`.lua`/`.tl`/`.fnl` template scripts at any depth are embedded. With
`--templating jade`, `app/provider/view.go` registers the FS-aware jade
compiler (`jade.New(views.Files)`) for `.pug` and `.jade`, and the controller
points at `pages/home.pug` and `partials/greeting.pug`; `gohtml` remains the
default and keeps the `.gotmpl` starter views.

It also wires the generators' registrations and appends the frontend ignore
rules to `.gitignore`, creating the file when absent:

| Wiring | Where | Notes |
|---|---|---|
| `provider.Disk(),` | above `provider.Web(),` in `app/boot.go` | the web provider resolves the disk during its own `Register`, so the order is a hard requirement |
| `AssetsFrom: assetsFromDisk,` and `Configure: publicFiles,` | above `// hex:web-provider` in `app/provider/web.go` | the built-asset mount and the hand-authored `web/public` mount |
| `provider.View(),` | above `// hex:providers` in `app/boot.go` | installs the renderer and the `asset()` template func |

The `.gitignore` entries are `node_modules/`, the package-manager debug logs,
and `/dist/` — the generated build tree, which goreleaser shares. Nothing under
`web/` is ignored: `web/resources` and `web/public` are hand-authored source and
`dist/web` is output. The append is idempotent and never refuses an existing
`.gitignore`, so adopting the frontend in a project `hex init` already gave one
needs no `--force`.

Every wiring step is preflighted before a file is written, so a project that
cannot be wired is refused instead of partially scaffolded. The frontend mounts
its build through the web provider, so an `app/boot.go` with no
`app/provider/web.go` stops the run up front — and so does a provider that has
lost its `// hex:web-provider` or `// hex:providers` marker:

```text
error: app/provider/web.go: marker "// hex:web-provider" not found as a bare line (add the marker to app/provider/web.go, or copy the provider from a fresh `hex init --web` scaffold)
```

Restore the marker and re-run; every step is idempotent, so a re-run with
`--force` never duplicates a registration. A pre-existing file the generator
would overwrite still aborts the run after the earlier files were written unless
you pass `--force`. `config/disk.toml` is the exception: it is the app's own
disk configuration, so an existing one is kept as-is and must gain its own
`[disks.web]` entry rooted at `dist/web`. With no `app/boot.go` at all (a
non-hex directory), the wiring is skipped silently and only the files are
written. The `justfile` recipes (`install-fe`, `build-fe`, `dev-fe`, ...) come
from `hex init --frontend`; an adopted project runs `pnpm --dir web …` directly
or copies the recipes in.

`pnpm` is pinned through `package.json`'s `packageManager` field, so Node 22's
bundled corepack provisions the exact version. Install dependencies with
`pnpm install` and commit the `pnpm-lock.yaml` it writes. See [[Views]] for the
template naming the generated views follow.

## Making a docs site

```text
hex make docs [flags]

--title string   site title (default: the module name, humanized)
```

`hex make docs` writes the collocated documentation source `hex gen docs`
reads, as a small starter you own from then on — not a copy of hex's own site.
There is no Go code: a docs site is content, a theme, and optionally a built
frontend ([[Build and style a docs site]]).

| Path | What it is |
|---|---|
| `docs/wiki/content/site.toml` | Identity, explicit sections, and the relative theme/assets layout. |
| `docs/wiki/content/start/overview.md` | The starter page. |
| `docs/wiki/theme/theme.toml` | Design tokens, emitted as CSS custom properties on every page. |
| `docs/wiki/theme/templates/` | One `html/template` per page kind, plus `partials/header` and `partials/footer`. |
| `docs/wiki/resources/` | Frontend CSS and JS. |
| `docs/wiki/package.json`, `docs/wiki/vite.config.js` | The Vite build, writing `dist/wiki/assets`. |
| `docs/wiki/README.md` | The build workflow, next to the source. |

The theme templates are copied verbatim: they are the site engine's templates,
not generator templates. The frontend depends on Vite only, and `site.toml`
points `theme` at `../theme` and `assets` at `../../../dist/wiki/assets`, so
`hex gen docs` and `hex gen docs --serve` need no flags from the project root.
The generated site depends on no framework theme, content, or assets:
everything is copied into `docs/wiki/` and owned by hand, so the starter is a
working site rather than a framework default.

It also wires the artifact workflow. An existing `justfile` gains one managed
recipe block, and `.gitignore` gains the docs install/build outputs:

| Recipe | Runs |
|---|---|
| `just docs-install` | `cd docs/wiki && pnpm install` |
| `just docs-fe` | `cd docs/wiki && pnpm exec vite build` (`dist/wiki/assets`) |
| `just docs-build` | `docs-fe`, then `hex gen docs` (`dist/wiki`) |
| `just docs-serve` | `hex gen docs --serve --dev` |

Both merges are idempotent: a rerun never duplicates the recipe block or an
ignore line, existing recipes survive, and an existing `/dist/` line is not
repeated. A project without a justfile is left alone, and a missing
`.gitignore` is created. A justfile that already defines a `docs-*` recipe is
refused before anything is written, rather than gaining a duplicate definition
that `just` cannot parse. The check reads the project's own justfile only: a
conflicting recipe imported from another justfile is not detected, so `just`
reports that duplicate. Files are refused before anything is written when a
target already exists, so a rerun over an existing docs tree needs `--force`.

The title is written into quoted TOML, JSON, and YAML strings, so quotes,
backslashes, and control characters are rejected rather than escaped.

```bash
hex make docs --title "Acme Docs"
cd docs/wiki && pnpm install && pnpm run build
cd ../.. && hex gen docs
```

## Making a Lua binding package

```text
hex make lua <package> [flags]

--provider   also scaffold <package>/lua/provider and wire it into app/boot.go
```

`hex make lua` scaffolds a Cobra-shaped Lua module for an existing Go package,
catalogues it in the application, and gives the application a visible
`<app> gen lua` command. It is the consumer half of [[Lua bindings]]:

| Path | Contents |
|---|---|
| `<package>/lua/module.go` | `New(bindings) *lua.Module` and the example `greet` function. |
| `<package>/lua/module.md` | Module documentation, embedded. |
| `<package>/lua/docs/greet.md` | Per-function documentation, embedded. |
| `<package>/lua/<module>.d.tl` | Placeholder Teal stub, replaced by `<app> gen lua`. |
| `<package>/lua/lua_test.go` | Black-box test for the module. |
| `app/lua/catalog.go` | The application catalogue, created once. |
| `app/command/lua_gen.go` | The `LuaGen(root)` command, created once. |
| `<package>/lua/provider/provider.go` | Only with `--provider`. |

```bash
hex make lua payment --provider
```

```text
→ /path/to/payment/lua/module.go
→ /path/to/payment/lua/module.md
→ /path/to/payment/lua/docs/greet.md
→ /path/to/payment/lua/payment.d.tl
→ /path/to/payment/lua/lua_test.go
→ /path/to/app/lua/catalog.go
→ /path/to/app/command/lua_gen.go
→ /path/to/app/command/root.go (added gen lua)
→ /path/to/payment/lua/provider/provider.go
→ /path/to/app/boot.go (import paymentluaprovider example.com/app/payment/lua/provider)
→ /path/to/app/boot.go (added paymentluaprovider.Provider)
```

The catalogue starts from `framework.ReadOnly()` — the framework modules, whose
stubs ship embedded in the hex packages and are never rewritten — and appends
this package's entry above `// hex:lua-modules`. A second run adds another entry
instead of replacing the file:

```go
func Catalog() []gen.Entry {
	return append(framework.ReadOnly(),
		gen.Entry{
			Module: func() *lua.Module { return paymentlua.New(paymentlua.Bindings{}) },
			Target: "payment/lua/payment.d.tl",
		},
		// hex:lua-modules
	)
}
```

Two consequences to plan for:

- the catalogue imports `hex/gen/framework`, which references every framework
  binding package, so the first scaffold needs a `go mod tidy`;
- `app/lua/catalog.go` and `app/command/lua_gen.go` are application code — the
  generator creates them once and never rewrites them, even with `--force`.

Before writing anything, the command preflights every file it will wire: a file
that has the marker but cannot take the wiring (a single-line import with no
block, a marker above a one-line declaration) fails the run with nothing
written. A *missing* marker is not a failure — the file is left alone, a `•`
skip action is reported, and the snippet is printed to stderr:

```text
app/boot.go has no // hex:providers marker; register the provider yourself:

	import paymentluaprovider "example.com/app/payment/lua/provider"

	...
	&paymentluaprovider.Provider{},
	...
```

The app-owned files are created once, so re-running the same package needs
`--force` for the module files and reports the application side as already
wired:

```bash
hex make lua payment --force
```

```text
→ /path/to/payment/lua/module.go
→ /path/to/payment/lua/module.md
→ /path/to/payment/lua/docs/greet.md
→ /path/to/payment/lua/payment.d.tl
→ /path/to/payment/lua/lua_test.go
• /path/to/app/lua/catalog.go (already wired)
• /path/to/app/command/lua_gen.go (exists; kept)
• /path/to/app/command/root.go (already wired)
```

A *different* package needs no `--force`: it appends its own catalogue entry and
reuses the generated command. The application-level `gen lua` command is
documented in [[hex gen]].

## The marker contract

Generators never parse Go. They insert a line above a marker comment and leave
the rest of the file alone.

| Marker | File | Inserted by |
|---|---|---|
| `// hex:providers` | `app/boot.go` | `make provider`, `make lua --provider`, `make frontend`, `make listener` |
| `// hex:commands` | `app/command/root.go` | `make command`, `make lua` |
| `// hex:commands:<group>` | `app/command/<group>/root.go` | `make command --group` |
| `// hex:routes` | `app/provider/routes.go` | `make controller`, `make middleware` |
| `// hex:events` | `app/provider/events.go` | `make listener` |
| `// hex:seeders` | `database/seeders/database_seeder.go` | `make seeder` |
| `// hex:lua-modules` | `app/lua/catalog.go` | `make lua` |
| `// hex:repl` | `app/provider/repl_bindings.go` | nothing — wire Lua module bindings by hand; REPL UI hooks are embedded `app/repl/*.{lua,tl,fnl}` scripts (no generator), see [[REPL Lua hooks]] |

Rules the generators rely on:

- the marker is the **first non-whitespace token on its own line**; a mention
  inside a doc comment is not a marker;
- the insertion inherits the marker line's indentation, which is why the
  scaffold's markers are indented inside the call they terminate;
- wiring is idempotent — re-running a generator does not insert a duplicate;
- a missing marker means the generator reports the file and prints what to add,
  never that it guesses a location;
- **never delete a marker.** Deleting one turns every future generator run in
  that file into a manual edit.

## Where to go next

- [[hex init]] — the scaffold that plants these markers.
- [[Providers]] — what a generated provider's `Register`/`Boot` should do.
- [[Database]] — how the generated SQL files are embedded and applied.
- [[Views]] — the template layout the frontend generator emits.
- [[Lua bindings]] — module descriptors behind `hex make lua`.
- [[hex gen]] — regenerating the Teal stubs the catalogue points at.
