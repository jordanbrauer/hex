---
title: hex
section: 1
header: hex manual
footer: hex
---

# NAME

hex - scaffolding CLI for the hex application framework

# SYNOPSIS

**hex** *command* [*arguments*] [*flags*]

# DESCRIPTION

hex is an opinionated Go application framework and a companion CLI that
scaffolds and extends applications built on it. The `init` command creates a
complete, runnable project; the `make` generators add correctly-placed,
correctly-wired code for providers, domains, models, migrations, commands,
adapters, controllers, middleware, events and listeners, jobs, policies,
requests, and tests.

**Prefer the generators over hand-authoring source.** They read the project's
`go.mod` to compute import paths, apply the framework's naming conventions, and
auto-wire new code into the application — the parts that are easy to get wrong
by hand. Every generating command accepts `--dry-run` to preview the files it
would write and wire without touching disk, and `--format json` to emit that
plan as machine-readable output for tooling and agents.

# CONVENTIONS

A hex project has a fixed layout: `app/` (the kernel wiring, providers,
commands, and controllers), `domain/` (pure business logic and port
interfaces), `infrastructure/` (adapters that implement those ports),
`config/` (TOML config, CUE schema, and the env map), and `database/`
(migrations).

Generators auto-wire code by inserting above marker comments —
`// hex:providers` in `app/boot.go`, `// hex:commands` in
`app/command/root.go`, `// hex:routes` in `app/provider/routes.go`,
`// hex:events` in `app/provider/events.go`, and `// hex:models` in
`app/provider/models.go`. **Never remove these markers**; they are how
`hex make` finds where to register new code.

# PLUGINS

`hex` looks for repo-local commands under `.hex/command/` (relative to the
current directory) and mounts each one it finds, written in Lua, Teal, or
Fennel. A missing `.hex/` is not an error. See **hex**(7) for the plugin
directory convention and the Lua API scripts run against.

See **hex**(7) for the full conventions guide, **hex**(5) for the config
file formats, and **hex**(3) for the embedded Lua API.

# COMMANDS

## hex init

Scaffold a new hex application in the given directory (or the current one).

Run without a name to scaffold into `.`; otherwise a subdirectory named `<name>`
is created. Interactive prompts fill in the Go module path, the binary name, the
database dialect, and which framework components to enable. Pass `--yes` to skip
the prompts and take the flag defaults instead.

The compiled binary name defaults to the project directory name; pass `--bin`
to set it independently, for example when scaffolding into a directory whose
name should not name the binary.

The generated project is runnable immediately: it wires an app kernel, a
provider registry, config, logging, and an embedded Lua REPL, and drops the
`// hex:*` marker comments that `hex make` uses to auto-wire new code. It also
scaffolds `database/seeders/database_seeder.go` (with the `// hex:seeders`
marker) and the `seed` command wired into `app/command/root.go`; `seed` runs
`DatabaseSeeder` after boot migrations and nothing seeds automatically on boot.

The generated SQLite provider leaves `database.dsn` empty and resolves it at
boot through `sqlite.DefaultPath`, which follows the OS per-user state
directory: `$XDG_STATE_HOME/<binary>/<binary>.db` or
`~/.local/state/<binary>/<binary>.db` on Linux,
`~/Library/Application Support/<binary>/<binary>.db` on macOS, and
`%LOCALAPPDATA%\<binary>\<binary>.db` on Windows. The directory is created on
first boot. Set `database.dsn` in `config/database.toml` (or bind it to an
environment variable) to override the default; `--db postgres` keeps its
`postgres://localhost:5432/<binary>?sslmode=disable` DSN and `--db none` omits
the database provider.

The generated config provider enables a per-user override layer by default,
resolved at runtime through `os.UserConfigDir()`: `$XDG_CONFIG_HOME/<binary>`
(or `~/.config/<binary>`) on Linux, `~/Library/Application Support/<binary>` on
macOS, and `%AppData%\<binary>` on Windows. Per-namespace files such as
`server.toml` merge over project config and framework defaults but below
environment bindings; a missing directory or file is ignored, while a
malformed or unreadable override fails boot with the file path.

Pass `--repl=false` to omit the REPL/`run` commands, the repl provider and
Lua bindings, and `config/repl.toml` from the scaffold.

Developer tooling — `.editorconfig`, a `.golangci.yml` lint config, and a
`.goreleaser.yaml` release config — is scaffolded by default. Opt out with
`--editorconfig=false`, `--lint=false`, or `--goreleaser=false`. Pass `--github`
to also scaffold a `.github/workflows/release.yml` that runs goreleaser on
tag push (implies `--goreleaser`).

Frontend views default to Go `html/template` (`.gotmpl`). Pass
`--templating jade` with `--web --frontend` to generate Pug starter views and
wire the FS-aware Jade compiler into the view provider.

Pass `--auth` to scaffold password authentication (implies `--web`): an
auth-safe `domain/user` model (hidden `password_hash`, default CRUD actions
disabled), SQL user repository, `config/auth.toml`, session middleware and
provider wiring, `/login`, `/logout`, and `/me` routes, an app `user create`
CLI command, a `myapp key generate` mount, and `users`/`sessions` migrations.
The generated User model has no roles column; roles stay application-owned or
come from a custom provider. Pass `--rbac` with `--auth` (requires a database)
to opt into managed RBAC: a neutral `authz_rules` migration from
`hex/policy/sql`, `app/provider/rbac.go` wiring `hex/auth/rbac/provider`,
`[rbac]` settings in `config/auth.toml`, Option A RBAC `Authorizer` helpers,
and `rbac assign/remove/grant/revoke/list` app CLI commands. Choose the guard
with `--guard session` (default), `--guard basic`, or `--guard file`
(HTTP Basic backed by a 0600 Argon2id `config/users.htpasswd`; `file` is the
only guard allowed with `--db none`). Combined with `--frontend js|ts`,
session auth also emits CSRF-wired layouts/forms (meta token, hidden `_csrf`
fields on login/logout) and the JS/TS HTMX/fetch/XSRF helper under
`web/resources/js/`.

Usage:

```
hex init [name] [flags]
```

Options:

`--ai` *string*
:   AI provider: openai, anthropic, none (default "none")

`--auth`
:   scaffold authentication (auth-safe User model, session login/logout/me, user create CLI)

`--bin` *string*
:   compiled binary name (default: project name)

`--cache`
:   scaffold a cache provider (memory backend)

`--cron`
:   scaffold a cron scheduler provider

`--db` *string*
:   database dialect: sqlite, postgres, none (default "sqlite")

`--dry-run`
:   print the actions without writing any files

`--editorconfig`
:   scaffold an .editorconfig (default "true")

`--featureflag`
:   scaffold a featureflag (GOFF) provider

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

`--frontend` *string*
:   frontend stack: js (no build), ts (Vite), none (default) (default "none")

`--github`
:   scaffold a GitHub Actions release workflow (implies --goreleaser)

`--goreleaser`
:   scaffold a .goreleaser.yaml release config (default "true")

`--guard` *string*
:   auth guard: session, basic, or file (used with --auth) (default "session")

`--i18n`
:   scaffold an i18n (gotext) provider

`--interactivity` *string*
:   frontend interactivity: alpine-htmx (default "alpine-htmx")

`--lint`
:   scaffold a .golangci.yml lint config (default "true")

`--module` *string*
:   Go module path (default: github.com/<user>/<name>)

`--policy`
:   scaffold a policy (Casbin) provider

`--queue` *string*
:   queue backend: memory or none (default "none")

`--rbac`
:   add managed RBAC to the auth scaffold (authz_rules migration, rbac provider, rbac CLI; used with --auth)

`--repl`
:   scaffold the REPL and run commands with their provider and Lua bindings (default "true")

`--styling` *string*
:   frontend styling: tailwind (default "tailwind")

`--telemetry` *string*
:   telemetry exporter: stdout, otlp, none (default "none")

`--templating` *string*
:   frontend templating: gohtml, jade (default "gohtml")

`--testing` *string*
:   frontend testing: vitest (default "vitest")

`--web`
:   scaffold a web (echo) server provider

`--yes`
:   skip interactive prompts, use flag defaults

Examples:

```sh
# Interactive: prompts for module path, binary name, and components
hex init myapp

# Non-interactive with an embedded SQLite database and web server
hex init myapp --db sqlite --web --yes

# Set the compiled binary name independently of the project directory
hex init myapp --bin mycli --yes

# Omit the REPL/run commands and their provider/bindings/config
hex init myapp --repl=false --yes

# Scaffold into the current directory
hex init . --yes

# A batteries-on service: queue, cron, policy, i18n, flags, telemetry, AI
hex init myapp --web --queue memory --cron --policy --i18n \
  --featureflag --telemetry stdout --ai anthropic --yes

# Skip lint/goreleaser scaffolding; add a GitHub Actions release workflow
hex init myapp --lint=false --goreleaser=false --yes
hex init myapp --github --yes

# Frontend with Pug/Jade starter views
hex init myapp --web --frontend ts --templating jade --yes

# Session/password authentication with managed RBAC (SQLite + web implied)
hex init myapp --auth --rbac --yes

# Auth with HTTP Basic backed by config/users.htpasswd (Argon2id)
hex init myapp --auth --guard file --db none --yes
```

## hex make

Generate correctly-placed, correctly-wired code for a hex project

Usage:

```
hex make
```

## hex make adapter

Generate an infrastructure adapter at
`infrastructure/<dialect>/<domain>_repository.go` — a stub implementation of
`domain/<domain>.Repository` backed by the given SQL dialect.

The generator produces `panic("not implemented")` stubs for the standard
`Repository` methods (Store, Get, List, Delete) that `hex make domain` scaffolds,
plus a compile-time `var _ <domain>.Repository = (*…)(nil)` assertion. If you
have extended the interface, add the extra methods by hand.

Usage:

```
hex make adapter <domain> [flags]
```

Options:

`--dialect` *string*
:   SQL dialect: sqlite or postgres (default "sqlite")

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# A SQLite adapter for domain/order.Repository
hex make adapter order

# A Postgres adapter
hex make adapter order --dialect postgres
```

## hex make auth

Add authentication to an existing hex project.

Emits app-owned auth code using the generator engine and markers:

- `domain/user/user.go` — a safe `hex/model` User with `id`, unique `email`,
  `password_hash` (persisted but hidden from HTTP/Lua/CLI/JSON/YAML/TOML), and
  readonly timestamps. There is no roles column; use `--rbac` for managed RBAC.
- `app/provider/models.go` (or wiring into the existing catalog) registers the
  User with `model.WithoutDefaultActions()` so no automatic CRUD endpoints,
  MCP tools, Lua actions, or CLI model commands appear.
- `infrastructure/<dialect>/user_auth_repository.go` — a SQL adapter over
  `database/sql` and `hex/hash` implementing `auth.UserProvider[user.User]`
  and `auth.PasswordProvider[user.User]` (`FindByID`, `Authenticate`,
  `SetPasswordHash`) plus a `Create` helper for the CLI.
- `database/migrations/<ts>_create_users.{up,down}.sql` once, plus
  `<ts>_create_sessions.{up,down}.sql` when the app has a database. Existing
  users/sessions migrations are never duplicated.
- `app/provider/auth.go` — wires `hex/auth/provider`, `hex/session/provider`,
  `hex/crypt/provider`, the generated repository factory, an example
  `Authorizer` with typed abilities, and `/login`, `/logout`, `/me` routes
  with session-load, auth-guard, and authorizer middleware. With the session
  guard, global middleware runs session load → optional auth guard (Principal
  and user) → CSRF → route guard; it mounts `hex/web/csrf` globally (safe/bearer
  exempt) so rendered
  pages set the XSRF cookie and all cookie-authenticated mutations, including
  login/logout, require a token.
- With a generated frontend (`--templating`/`--frontend` or `hex make
  frontend`), the home template gains login/logout forms with hidden `_csrf`
  fields (`csrfField`) above the `hex:auth-forms` marker; layouts already
  carry the `csrfToken` meta tag and the JS/TS HTMX/fetch helper.
- `app/controller/auth.go` — login/logout/me handlers returning only the safe
  public user projection (id + email). There is no self-registration,
  password-change, or reset UI.
- `config/auth.toml` — the selected guard/provider (session, basic, or file)
  and throttle settings. Config sources are wired into
  `app/provider/config.go`. With `--rbac` it also carries the `[rbac]`
  (`auth.rbac`) enabled/dialect settings.
- `app/command/user/create.go` — an app CLI `user create --email ...` command
  that reads the password from stdin / `--password-stdin` or a hidden prompt
  and hashes it with `hex/hash`. With the file guard it updates
  `config/users.htpasswd`.
- `config/users.htpasswd` (0600, Argon2id PHC) in `--guard file` mode, and
  mounts `myapp key generate` from `hex/crypt/provider` in `app/command/root.go`.

With `--rbac`, managed RBAC is added on top of the same auth scaffold:

- `database/migrations/<ts>_create_authz_rules.{up,down}.sql` from
  `hex/policy/sql` (neutral `kind/subject/object/action/effect` schema; no
  `casbin_rule`, `ptype`, `v0..v5`, or `user_roles`).
- `app/provider/rbac.go` — `provider.RBAC()` wiring `hex/auth/rbac/provider`
  into `app/boot.go` after the database and before `provider.Auth()`, so auth
  guards receive RBAC-enriched `Principal.Roles` and request context carries
  the RBAC service.
- `config/auth.toml` gains `[rbac] enabled = true`
  (`auth.rbac.*`) and `app/provider/config.go` adds
  `rbacprovider.Configs()`.
- `app/provider/auth.go`'s `Authorizer` uses the Option A RBAC helpers
  (`rbac.Named`, `rbac.Collection`, `rbac.Authorize`, `rbac.Require`) inside
  typed `auth.Authorizer` abilities, keeping ownership checks in Go.
- `app/command/rbac/root.go` — `rbac assign/remove/grant/revoke/list`
  commands persisted through `authz_rules`, mounted in `app/command/root.go`.

Flags:

- `--guard session|basic|file` selects the auth guard (default `session`).
  `session` and `basic` require a configured database; `file` can run without
  one using the local file session store.
- `--rbac` adds managed RBAC (requires a configured database).
- `--dialect sqlite|postgres` overrides the dialect detected from
  `config/database.toml`.

Before writing anything the command preflights target conflicts and every
marker/anchor wiring; a run that cannot wire cleanly leaves the project
untouched. Existing migrations and `config/users.htpasswd` are kept. Use
`--dry-run` to preview and `--format json` for machine-readable actions.

Usage:

```
hex make auth [flags]
```

Options:

`--dialect` *string*
:   SQL dialect override: sqlite or postgres (default: read from app config)

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

`--guard` *string*
:   auth guard: session, basic, or file (default "session")

`--rbac`
:   add managed RBAC (authz_rules migration, rbac provider, Authorizer helpers, rbac CLI)

Examples:

```sh
# Add default session/password auth (SQLite detected from config/database.toml)
hex make auth

# Add auth with managed RBAC (authz_rules migration, rbac provider, rbac CLI)
hex make auth --rbac

# Use HTTP Basic backed by config/users.htpasswd (Argon2id)
hex make auth --guard file

# Preview the auth scaffold without writing files
hex make auth --dry-run

# Machine-readable output for tooling / agents
hex make auth --dry-run --format json
```

## hex make command

Generate a Cobra command wired into the application.

Without `--group`, the command lands at `app/command/<name>.go` and is registered
against the root's `// hex:commands` marker.

With `--group`, the command lands at `app/command/<group>/<name>.go` and is
registered against the group's `// hex:commands:<group>` marker. The group's
`root.go` is generated automatically the first time and wired into the top-level
command; existing group roots are never overwritten, preserving prior
registrations.

Usage:

```
hex make command <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

`--group` *string*
:   parent command group (creates a subcommand)

Examples:

```sh
# A top-level command: app/command/migrate.go, wired into root
hex make command migrate

# A grouped subcommand: app/command/user/create.go under a "user" group
hex make command create --group user

# Preview the files and wiring
hex make command create --group user --dry-run
```

## hex make controller

Generate an HTTP controller at `app/controller/<name>.go` and wire its routes
into `app/provider/routes.go` above the `// hex:routes` marker.

By default a single `Index` handler with a `GET /<name>` route is scaffolded.
Use `--all` for full RESTful CRUD (index/show/store/update/destroy) or
`--actions` to pick a comma-separated subset.

Requires `--web` to have been enabled at `hex init` so the Routes provider and
the `app/controller/` package already exist.

Raw Echo controllers are the escape hatch for endpoints outside the model
action projection. Model CRUD and custom actions belong in registered models
and the model HTTP/OpenAPI adapter (`hex/model/http`, programmatic OpenAPI 3.1,
no Huma); raw controllers and their routes coexist on the same Echo server.

Usage:

```
hex make controller <name> [flags]
```

Options:

`--actions` *string*
:   comma-separated list of actions (index,show,store,update,destroy)

`--all`
:   scaffold full RESTful CRUD (index/show/store/update/destroy)

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# A single Index handler + GET /users route
hex make controller users

# Full RESTful CRUD
hex make controller users --all

# A chosen subset of actions
hex make controller users --actions index,show,store

# Preview the controller and route wiring without writing
hex make controller users --all --dry-run
```

## hex make docs

Add a documentation site source tree to an existing hex project.

Emits the collocated docs source hex's own documentation uses, as a small
starter you own from here on — not a copy of hex's site:

  docs/wiki/content/       Markdown pages and site.toml (title, sections, layout)
  docs/wiki/content/start/overview.md  one starter page
  docs/wiki/theme/         theme.toml tokens and one template per page kind
  docs/wiki/resources/     frontend CSS and JS
  docs/wiki/package.json   the Vite build (pnpm)
  docs/wiki/vite.config.js builds straight into dist/wiki/assets
  docs/wiki/README.md      the build workflow, next to the source

The generated site depends on no framework theme, content, or assets:
everything is copied into docs/wiki and owned by hand. The theme templates are
plain html/template and the frontend depends only on Vite, so the starter is a
working site rather than a framework default.

Wiring: the command adds a managed block of docs recipes to the project
justfile (docs-install, docs-fe, docs-build, docs-serve) and the docs frontend
outputs to .gitignore. Both merges are idempotent: a rerun never duplicates a
recipe block or an ignore line. A project without a justfile is left alone, and
a missing .gitignore is created. The justfile check reads the project's own
justfile; a conflicting docs-* recipe imported from another justfile is not
detected, so `just` reports the duplicate when it parses the tree.

The build workflow:

  cd docs/wiki && pnpm install && pnpm run build   # → dist/wiki/assets
  hex gen docs                                     # → dist/wiki (preserves assets)
  hex gen docs --serve --dev                       # live preview on :8080

hex gen docs reads docs/wiki/content by default and writes dist/wiki, so no
flags are needed from the project root. dist/wiki is generated output and is
never committed.

Re-running over existing docs files needs --force. The generated site.toml
takes its title from the module name unless --title overrides it; the title is
written into quoted TOML, JSON, and YAML strings, so quotes, backslashes, and
control characters are rejected.

Usage:

```
hex make docs [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

`--title` *string*
:   site title (default: the module name, humanized)

Examples:

```sh
# Scaffold the starter docs source into docs/wiki and wire the docs recipes
hex make docs

# Set the site title written to docs/wiki/content/site.toml
hex make docs --title "Acme Docs"

# Preview what would be written without touching the project
hex make docs --dry-run

# Re-run over an existing docs tree
hex make docs --force
```

## hex make domain

Generate a domain package at `domain/<name>/` containing the entity
(`<name>.go`), the `Repository` port interface (`repository.go`), the `Service`
use-cases (`service.go`), and sentinel errors (`errors.go`).

The name is normalised to a lower-case package name and a PascalCase type. The
domain package depends on nothing outside itself — infrastructure implements the
`Repository` port via `hex make adapter`.

Usage:

```
hex make domain <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate domain/order/{order,repository,service,errors}.go
hex make domain order

# Preview the four files without writing them
hex make domain order --dry-run
```

## hex make event

Generate an event payload struct and topic constant at `app/event/<snake>.go`.

The struct name is PascalCase and the topic is the lower-case snake_case name
with underscores replaced by dots (`order-placed` -> `order.placed`). Emit the
event with `app.Emit(event.OrderPlacedName, event.OrderPlaced{...})`; pair it
with `hex make listener` to subscribe a handler.

Usage:

```
hex make event <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/event/order_placed.go with OrderPlacedName and OrderPlaced
hex make event order-placed

# Preview without writing
hex make event order-placed --dry-run
```

## hex make factory

Generate a typed model factory at `database/factories/<snake>_factory.go`.

The factory is app-owned Go code, not a framework runtime package. It imports
`github.com/brianvoe/gofakeit/v7` for seeded fake defaults and the domain
package's `Repository` port for persistence:

  Definition()    generated field defaults from the seeded gofakeit.Faker
  State(...)      fluent mutators overriding fields after Definition
  Count(n)        fluent batch size (default 1)
  Make()          unpersisted values, filling empty string IDs and timestamps
  Create(ctx)     persist through Repository.Create or an injected create func

The model is inferred from the factory name (`widget` -> `domain/widget`) or
supplied with `--model=<model>`. Fields are read from the generated model
struct's tags: primary keys and readonly timestamps are filled by Make, and
`oneof` validation values become deterministic fake choices. Fields with
unsupported types stay zero for you to fill.

Run `go mod tidy` after the first factory in a project so gofakeit is recorded
in go.mod/go.sum.

Usage:

```
hex make factory <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

`--model` *string*
:   model name to generate the factory for (default: inferred from <name>)

Examples:

```sh
# Generate database/factories/widget_factory.go for domain/widget
hex make factory widget --model=widget

# Infer the model from the factory name
hex make factory widget

# Preview the generated factory without writing
hex make factory widget --model=widget --dry-run
```

## hex make frontend

Add a frontend toolchain to an existing hex project.

Emits the normal frontend project files — package.json, Vite/esbuild
build config, Tailwind input, JS entry, view templates, test config,
and the provider wiring — the same scaffolding `hex init --frontend`
writes, but into an existing project.

The frontend source is collocated under web/:

  web/package.json        pnpm dependencies + build tooling
  web/biome.json          lint/format config
  web/vitest.config.js    test config
  web/vite.config.js      Vite config (--ts only)
  web/tsconfig.json       TypeScript config (--ts only)
  web/resources/          CSS and JS/TS source
  web/views/              view templates (embedded; gohtml default, Pug/Jade optional)
  web/public/             hand-authored static files, served at / by web.Static
  config/disk.toml        the "disk.web" disk rooted at dist/web
  dist/web                build output (`just build-fe`), gitignored

Nothing is written to a root resources/ or public/ tree, and public/ is
never build output: `just build-fe` writes dist/web, which the web
provider mounts under /assets. Views reference files with asset(...),
e.g. asset("css/app.css"), rather than hard-coded /css, /js or /vendor
URLs.

With --templating gohtml (the default) the starter views are .gotmpl files
under web/views/ and app/provider/view.go uses the default html/template
engine. With --templating jade it emits .pug layout/page/partial files
instead, and wires the FS-aware jade compiler into app/provider/view.go so
.pug (and the .jade alias) preprocessors resolve includes and extends over
the embedded views filesystem. Existing files are only replaced with
--force.

The generated layout always includes a CSRF meta tag rendered by the
view/provider helper (`{{ csrfToken }}` in gohtml,
`meta(name="csrf-token" content=csrfToken())` in Pug), and the JS/TS entry
carries a `web/resources/js/csrf.js` or `csrf.ts` helper that adds
`X-CSRF-Token` (or the optional `__Host-XSRF-TOKEN` cookie as
`X-XSRF-TOKEN`) to mutating HTMX `configRequest` and `csrfFetch`/`apiFetch`
requests without logging tokens. Without auth/CSRF the empty meta and absent
cookie make the helper inert. When the project already has session auth/CSRF
(config/auth.toml with guard = "session" or app/provider/auth.go wiring
hex/web/csrf), the generator inserts login/logout forms with hidden
`{{ csrfField }}` / `!= csrfField()` fields above the home template's
`hex:auth-forms` marker.

Wiring: the disk provider that serves dist/web must register before the
web provider, so `hex make frontend` inserts provider.Disk() above
provider.Web() in app/boot.go, sets AssetsFrom and Configure above the
`// hex:web-provider` marker in app/provider/web.go, and registers
provider.View() above the `// hex:providers` marker. The project needs
the web provider — a `hex init --web` scaffold — because the frontend
mounts its build through it; without app/provider/web.go, or with
either marker missing, the generator stops before writing anything.

config/disk.toml is your app's own disk configuration: an existing one is
kept even with --force, so add a [disks.web] entry rooted at dist/web to
it yourself. The justfile recipes (build-fe, dev-fe, install-fe, ...)
come from `hex init --frontend`; in an adopted project run
`pnpm --dir web ...` directly or copy the recipes in.

Options mirror the usual project-generator questions:

  --styling       tailwind (default)
  --interactivity alpine-htmx (default)
  --templating    gohtml (default) or jade (Pug)
  --testing       vitest (default)
  --ts            TypeScript + Vite build (otherwise plain JS, no build)

Files are written under --dir (default "."); re-running over existing
files needs --force.

The emitted package.json pins pnpm through its packageManager field, so
Node 22's bundled corepack provisions that exact version. Install the
dependencies with `pnpm install --dir web` (or `just install-fe`), then
commit the web/pnpm-lock.yaml it writes — a generator cannot precompute
a lockfile for every frontend flavour.

Usage:

```
hex make frontend [flags]
```

Options:

`--dir` *string*
:   project root to write into (default ".")

`--force`
:   overwrite existing files

`--interactivity` *string*
:   client stack: alpine-htmx (default "alpine-htmx")

`--styling` *string*
:   styling solution: tailwind (default "tailwind")

`--templating` *string*
:   view engine: gohtml, jade (default "gohtml")

`--testing` *string*
:   test runner: vitest (default "vitest")

`--ts`
:   TypeScript + Vite build variant

Examples:

```sh
# Add the default frontend (tailwind, alpine + htmx, go templates, vitest)
hex make frontend

# TypeScript + Vite build variant
hex make frontend --ts

# Into another directory
hex make frontend --dir=./apps/docs

# Pug/Jade views with the FS-aware compiler wired into the view provider
hex make frontend --templating jade --ts
```

## hex make job

Generate a typed queued job at `app/job/<snake>.go`.

The file carries the job name constant, a `Payload` struct, and a
`Register<Name>(runner *jobs.Runner)` function that decodes the JSON payload
and calls `runner.Register`. Register it with the application's
`jobs.Runner` during provider boot.

No marker wiring is generated: hex has no built-in jobs-runner provider seam,
so the runner is application-owned.

Usage:

```
hex make job <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/job/send_email.go
hex make job send-email

# Preview without writing
hex make job send-email --dry-run
```

## hex make listener

Generate an event listener at `app/listener/<snake>.go` and subscribe it to the
hex event bus.

On first use the command creates `app/provider/events.go` with an `Events`
provider and a `// hex:events` marker, registers `&provider.Events{}` above
`// hex:providers` in `app/boot.go`, and adds the listener import and call
above `// hex:events`. Later runs accumulate listeners above the same marker.

The listener subscribes to the event bus topic derived from the name
(`order-placed` -> `order.placed`); pair it with `hex make event` for the
payload type.

Usage:

```
hex make listener <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/listener/order_placed.go and wire it into provider.Events
hex make listener order-placed

# Preview the listener and provider wiring without writing
hex make listener order-placed --dry-run
```

## hex make lua

Scaffold a decision-18 Lua binding package for an existing hex package at
`<package>/lua`, catalogue it in the application, and give the application a
`gen lua` command.

The generated module is Cobra-shaped: `module.go` exports
`New(bindings) *lua.Module`, private handlers use the shared `(value, err)`
convention, and module metadata lives in real embedded files (`module.md`,
`docs/<func>.md`). The scaffold starts with one documented example function,
`greet`, that shows typed arguments and a typed options table decoded with
`Call.OptDecode`.

Teal stubs are generated, never hand-written. The command creates
`app/lua/catalog.go` on the first run — the application's catalogue, which
starts from the framework modules as read-only entries
(`framework.ReadOnly()`: their stubs ship embedded in the hex packages, so
`gen lua` never rewrites them) and appends this package's entry with the target
`<package>/lua/<module>.d.tl`. Later runs add the new entry above the
`hex:lua-modules` marker, so entries accumulate instead of being overwritten.
The application's own entries are literal values: comment one out or delete it
to drop that module, the same way providers are removed from the list in
`app/boot.go`. Framework modules are dropped by filtering the
`framework.ReadOnly()` slice instead.

The command also writes `app/command/lua_gen.go` once and mounts `LuaGen(root)`
above `// hex:commands` in `app/command/root.go` (the mount assumes the tree's
variable is named `root`, as `hex init` scaffolds), so the application binary
gains a visible `gen lua` command. Run it from the project root after changing
a descriptor and commit the regenerated stub:

    myapp gen lua

It writes only the application's own stubs; the framework's stubs are never
regenerated by the application.

The catalogue imports the framework catalogue (`hex/gen/framework`), which
references every framework binding package, so the first scaffold needs a
`go mod tidy` to record the new module graph in go.mod/go.sum.

A placeholder stub carrying the example function's signature is scaffolded so
the package builds and Teal type-checks before that first generation.

With `--provider`, the command also writes `<package>/lua/provider` — the
module installed in `Register`, a silent no-op when no shared lua environment
is bound — and registers it above `// hex:providers` in `app/boot.go`. When the
marker is missing it prints the import and registration snippet instead of
editing arbitrary Go.

Before writing anything, the command preflights every file it will wire:
`app/boot.go` (with `--provider`), `app/command/root.go`, and an existing
`app/lua/catalog.go`. A file that carries the marker but cannot take the wiring
— a single-line `import` with no import block, or the marker above a one-line
declaration — is rejected with an error and the run stops with nothing written,
so no partial scaffold is left behind. A missing marker is not a failure: that
file is left alone and the wiring snippet is printed instead. `--dry-run` runs
the same preflights and reports the same rejections without touching disk.

Usage:

```
hex make lua <package> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

`--provider`
:   also scaffold <package>/lua/provider and wire it into app/boot.go

Examples:

```sh
# Scaffold payment/lua with the greet example and embedded docs
hex make lua payment

# Also scaffold payment/lua/provider and wire it into app/boot.go
hex make lua payment --provider

# Preview the files, catalogue entry, and marker wiring without touching disk
hex make lua payment --provider --dry-run

# Machine-readable output for tooling / agents
hex make lua payment --provider --dry-run --format json

# Then, from the project root, regenerate this app's own Teal stubs
myapp gen lua
```

## hex make middleware

Generate an Echo middleware at `app/middleware/<snake>.go` and wire it into the
web server above the `// hex:routes` marker in `app/provider/routes.go`.

The generated function returns `echo.MiddlewareFunc`; add your request
inspection or augmentation there. The generator also adds the
`<module>/app/middleware` import and an `e.Use(middleware.<Name>())` call.
The project must have been scaffolded with `--web` so the Routes provider and
its marker exist.

Usage:

```
hex make middleware <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/middleware/request_context.go and register it on the Echo server
hex make middleware request-context

# Preview the middleware and route wiring without writing
hex make middleware request-context --dry-run
```

## hex make migration

Generate a timestamped migration pair at
`database/migrations/<timestamp>_<name>.{up,down}.sql`.

The timestamp is in the format golang-migrate expects (`yyyyMMddHHmmss`),
lexically sortable and unique to the second. When the name follows the
`create_<table>_table` convention the stubs are pre-filled with a matching
`CREATE TABLE` / `DROP TABLE`; edit them to add your real schema.

Usage:

```
hex make migration <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# create_users_table -> a CREATE TABLE users / DROP TABLE users pair
hex make migration create_users_table

# A free-form migration name
hex make migration add_index_to_orders
```

## hex make model

Generate a code-first model package, raw SQL migration pair, model catalog
registration, and optional SQL adapter using the hexagonal layout.

Files:

- `domain/<name>/<name>.go` — a model struct with `model:"primary"` on `ID`,
  `db` column tags, `validate` rules, relation tags, and readonly timestamps.
- `domain/<name>/repository.go` — the `Repository` persistence port
  (`Query(ctx) model.Query[T]`, `Create`, `Update`, `Delete`) and
  `ErrNotFound`. Read inputs stay primitive on actions; `Query[T]` is the
  repository/adapter read contract.
- `database/migrations/<timestamp>_create_<table>.{up,down}.sql` — standalone,
  hand-editable raw SQL with columns, primary key, timestamps, and foreign
  keys/pivot tables for relations. Skip with `--migration=false`.
- `app/provider/models.go` — the application model catalog provider, created
  on first use or updated above the `// hex:models` marker, and registered in
  `app/boot.go` above `// hex:providers`. The generated `model.Define[T]()`
  needs no descriptor.
- `infrastructure/<dialect>/<name>_repository.go` — optional SQL adapter,
  requested with `--adapter sqlite|postgres`. It implements the domain port:
  reads delegate to `hex/model/sql` (`modelsql`) with filters, sorts, paging,
  counts, and relation includes; writes use goqu and the model's `db` tags; and
  the adapter implements `model.Transactor` so action writes and reads share
  one SQL transaction. No adapter is generated in the domain.

Declare fields with repeatable `--field name:type[:rules]` flags. Types are
`string`, `int`, `int64`, `float64`, `bool`, `time`, and `bytes`; append `?`
for a nullable pointer (except bytes). Rules use the model `validate` tag
grammar, for example `--field email:string:required,email`.

Declare relations with repeatable `--relation field:kind[:target[:pivot]]`
flags, where kind is `belongs_to`, `has_many`, or `many_to_many`. Targets are
model type names in sibling `domain/<target>/` packages; `belongs_to` adds a
foreign-key field and column, and `many_to_many` adds a pivot table (singular
alphabetical name by default, or an explicit pivot).

Names follow `hex/str` inflection: the package is the lower-case model name,
the type is PascalCase, tables are plural snake_case, and foreign keys are
singular snake_case `_id`. Use `--table` to override the table name, and
`--dialect sqlite|postgres` to choose migration SQL when no adapter dialect is
given.

Before writing anything the command preflights target file conflicts and every
marker wiring; a run that cannot parse or wire leaves the project untouched.
`--dry-run` previews files and wiring, `--force` overwrites generated files
(never existing catalog entries), and `--format json` emits machine-readable
actions.

Usage:

```
hex make model <name> [flags]
```

Options:

`--adapter` *string*
:   also generate a SQL adapter: sqlite, postgres, or none

`--dialect` *string*
:   SQL dialect for migrations: sqlite or postgres (default "sqlite")

`--dry-run`
:   print the actions without writing any files

`--field` *stringArray*
:   field declaration name:type[:rules] (repeatable; types: string, int, int64, float64, bool, time, bytes; suffix ? for nullable) (default "[]")

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

`--migration`
:   generate raw SQL up/down migrations (default "true")

`--relation` *stringArray*
:   relation declaration field:kind[:target[:pivot]] (repeatable; kinds: belongs_to, has_many, many_to_many) (default "[]")

`--table` *string*
:   override the table name (default: plural snake_case of the model name)

Examples:

```sh
# Generate domain/widget, raw SQL migrations, catalog wiring, and a SQLite adapter
hex make model widget --field name:string:required --field price_cents:int --adapter sqlite

# Nullable fields, validation rules, and a custom table name
hex make model article --field title:string:required --field body:string? --table articles

# Relations: belongs_to/foreign key and many_to_many pivot
hex make model post --field title:string:required \
  --relation author:belongs_to:Author \
  --relation tags:many_to_many:Tag \
  --adapter postgres

# Skip migrations and preview the generated files without touching disk
hex make model widget --field name:string --migration=false --dry-run

# Machine-readable output for tooling / agents
hex make model widget --field name:string --adapter sqlite --dry-run --format json
```

## hex make policy

Generate a typed authorization policy at `app/policy/<snake>.go`.

The file returns an `auth.Option` registering a named ability with
`auth.Define`, ready to pass to `auth.NewAuthorizer(...)` alongside the
application's other policy options. Add resource or collection abilities by
hand.

Policies use hex's typed Go `hex/auth` authorization seam, not Casbin policy
CSV files; no provider wiring is generated because the application owns its
`auth.Authorizer` composition.

Usage:

```
hex make policy <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/policy/project.go with ProjectPolicy()
hex make policy project

# Preview without writing
hex make policy project --dry-run
```

## hex make provider

Generate a service provider at `app/provider/<name>.go` and wire it into
`app/boot.go` above the `// hex:providers` marker.

The name is normalised to PascalCase for the type and lower-case snake_case for
the filename. The generated provider embeds `provider.Base`; add your bindings in
`Register` and open resources or start goroutines in `Boot`.

Usage:

```
hex make provider <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/provider/payments.go and wire it into app/boot.go
hex make provider payments

# Preview what would be written and wired, without touching disk
hex make provider payments --dry-run

# Machine-readable output for tooling / agents
hex make provider payments --dry-run --format json
```

## hex make request

Generate a request payload and validation helper at `app/request/<snake>.go`.

The file contains the payload struct, a `validate.Struct` schema over
`validate.Shape` rules, a `Validate` method returning `validate.ToError`
(rendered by hex/web as RFC 9457 `application/problem+json`), and a
`Bind<Name>(*echo.Context)` helper that decodes and validates the request.

Add fields to the struct and matching rules to the schema. Wiring is left to
the receiving controller or handler.

Usage:

```
hex make request <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/request/create_user.go
hex make request create-user

# Preview without writing
hex make request create-user --dry-run
```

## hex make seeder

Generate a database seeder at `database/seeders/<snake>_seeder.go`.

The seeder is an app-owned type with `Run(ctx context.Context, deps Deps)
error`. Write seed data through domain repositories and the factories under
`database/factories` rather than raw SQL.

On first use the command creates `database/seeders/database_seeder.go` if it
does not exist. Later runs register the new seeder's `Run` call above the
`// hex:seeders` marker in `DatabaseSeeder`; the generated app's `seed` command
calls `DatabaseSeeder` after migrations. No provider seeds automatically on
boot.

Usage:

```
hex make seeder <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate database/seeders/widget_seeder.go and register it with DatabaseSeeder
hex make seeder widget

# Preview the seeder and DatabaseSeeder wiring without writing
hex make seeder widget --dry-run
```

## hex make test

Generate a black-box kernel test at `app/<snake>_test.go` (`package app_test`).

The generated test boots the application with `hex.New()` and
`app.Bootstrap`, registers `kernel.Shutdown` cleanup, and leaves a TODO for the
behaviour under test. Put test fixtures under `testdata/` and embed them with
`//go:embed`.

Usage:

```
hex make test <name> [flags]
```

Options:

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Generate app/user_test.go
hex make test user

# Preview without writing
hex make test user --dry-run
```

## hex publish

Copy the config files that a hex framework provider ships (via its embedded
`Configs()` fs.FS) into your project's `config/` directory so you can inspect and
edit them. Files are copied as-is; the framework's original defaults still apply
as a fallback when your local copy is missing a field.

Pass `--all` to publish every framework component at once. Pass `--force` to
overwrite files you have already published.

Components: cache, db, log, telemetry, web.

Usage:

```
hex publish [component] [flags]
```

Options:

`--all`
:   publish every framework component

`--dry-run`
:   print the actions without writing any files

`--force`
:   overwrite existing files

`--format` *string*
:   output format: text or json (default "text")

Examples:

```sh
# Publish the web server's default config into config/
hex publish web

# Publish every framework provider's configs
hex publish --all

# Overwrite configs you have already published
hex publish web --force
```

## hex repl

Opens an interactive Teal, Lua or Fennel REPL against
the app's shared Lua environment. The mode comes from
--mode, then repl.mode in the config (a scaffold ships
"fennel"), then the Teal code fallback. Every module
registered by framework and consumer providers is available
via require(). The default view is a compact inline prompt;
Ctrl+O toggles the full-screen layout and HUD, Ctrl+B toggles
the hidden model/action browser panel in full view, and Ctrl+R
searches command history in reverse. In full view, typing a
completable token opens a completion popup (Tab/Shift+Tab or
Up/Down select, Enter accepts, Esc dismisses).

Exit with Ctrl+D, "exit", or "quit".

Usage:

```
hex repl [flags]
```

Options:

`--mode` *string*
:   override configured mode: teal (tl) | lua | fennel (fnl)

## hex run

Executes a script inside the app's shared Lua environment,
so every module registered by framework and consumer
providers (db, config, log, env, events, cache, queue, …)
is directly available.

Source can come from a file arg, --code, or stdin (`-`).
File extensions (.lua, .tl, .fnl) pick the language;
--lang forces it for inline/stdin source.

Usage:

```
hex run [file] [flags]
```

Options:

`--check`
:   validate syntax/types without executing

`--code`, `-c` *string*
:   inline source (mutually exclusive with a file arg)

`--lang` *string*
:   force language for inline/stdin source: lua, teal, fennel

# SEE ALSO

**hex**(3) for the embedded Lua API, **hex**(5) for the config
file formats, and **hex**(7) for the framework conventions guide.
