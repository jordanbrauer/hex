---
title: hex init
summary: "Scaffold a complete hex project: every flag and prompt, the files it writes, the marker comments it plants, the post-init steps that make it run, and the traps around version pinning and --force."
aliases: [hex init command, init, project generator]
tags: [reference, cli]
verified_until: 2027-06-08
infobox:
  command: "`hex init [name]`"
  related: "[[CLI]], [[hex make]], [[Install and scaffold your first project]], [[Configuration]]"
---

# hex init

`hex init` writes a runnable hex application — kernel bootstrap, provider
registry, config tree, logging, the embedded Lua REPL, and the `// hex:*` marker
comments every generator depends on. It is the only command that creates a
project; everything after it is [[hex make]] adding to one.

Run it once per project. It writes files but never deletes them, never runs
`go mod tidy`, and never initializes a git repository — see
[[Install and scaffold your first project]] for the guided path from install to
a running route.

## Usage

```text
hex init [name] [flags]
```

The argument is the project directory *and* the default binary name. Omit it,
or pass `.`, to scaffold into the current directory, which then supplies the
name from its own base name. The name may not contain path separators. Pass
`--bin` to name the compiled binary independently of the directory.

```bash
hex init quickstart
```

```text
→ /path/to/quickstart/
→ /path/to/quickstart/main.go
→ /path/to/quickstart/app/boot.go
...
→ /path/to/quickstart/lib/.gitkeep

hex project created at quickstart

Next steps:
  cd quickstart
  go mod tidy
  go run .
```

Each line is one filesystem action: `→` for a create, overwrite, wire, or
mkdir (directories get a trailing `/`), `•` for a skip. Paths are absolute. The
success banner is suppressed by `--format json` and by `--dry-run`.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--module` | `github.com/<user>/<name>`, or `example.com/<name>` when no OS user is resolvable | Go module path written to `go.mod` and every import. |
| `--bin` | project directory name | Compiled binary name written into the CLI root, justfile, goreleaser config, per-user SQLite state path, per-user config directory, and README. |
| `--db` | `sqlite` | Database dialect: `sqlite`, `postgres`, or `none`. |
| `--cache` | `false` | Cache provider with the memory backend. |
| `--cron` | `false` | Cron scheduler provider. |
| `--web` | `false` | Echo HTTP server provider, routes provider, and controller package. |
| `--queue` | `none` | Queue backend: `memory` or `none`. |
| `--telemetry` | `none` | Telemetry exporter: `stdout`, `otlp`, or `none`. |
| `--policy` | `false` | Casbin policy provider plus `policy/` model and CSV. |
| `--i18n` | `false` | gotext translation provider plus `locales/`. |
| `--featureflag` | `false` | GO Feature Flag provider plus `flags/`. |
| `--ai` | `none` | AI provider: `openai`, `anthropic`, or `none`. |
| `--frontend` | `none` | Frontend stack: `js` (no build), `ts` (Vite), or `none`. Requires `--web`. |
| `--styling` | `tailwind` | Frontend styling. Only `tailwind` is supported today. |
| `--interactivity` | `alpine-htmx` | Frontend client stack. Only `alpine-htmx` is supported today. |
| `--templating` | `gohtml` | View engine: `gohtml` (Go `html/template`) or `jade` (Pug/Jade via `hex/view/jade`). |
| `--testing` | `vitest` | Frontend test runner. Only `vitest` is supported today. |
| `--auth` | `false` | Scaffold password authentication (implies `--web`): auth-safe User model, auth repository, session login/logout/me, `user create` CLI, key command mount, and migrations. |
| `--guard` | `session` | Auth guard used with `--auth`: `session`, `basic`, or `file`. `session`/`basic` require a database; `file` runs without one using `config/users.htpasswd`. |
| `--rbac` | `false` | Add managed RBAC to the auth scaffold (used with `--auth`; requires a database): neutral `authz_rules` migration, `app/provider/rbac.go`, `[rbac]` config, Option A Authorizer helpers, and `rbac` CLI commands. |
| `--repl` | `true` | Scaffold the `repl` and `run` commands, the repl provider and Lua bindings, and `config/repl.toml`; opt out with `--repl=false`. |
| `--editorconfig` | `true` | Write `.editorconfig`; opt out with `--editorconfig=false`. |
| `--lint` | `true` | Write `.golangci.yml`; opt out with `--lint=false`. |
| `--goreleaser` | `true` | Write `.goreleaser.yaml`; opt out with `--goreleaser=false`. |
| `--github` | `false` | Write `.github/workflows/release.yml`; implies `--goreleaser`. |
| `--yes` | `false` | Skip the prompts and take these flag values. |
| `--force` | `false` | Write even when the target already contains a `go.mod`, overwriting files. |
| `--dry-run` | `false` | Print the actions without touching disk. |
| `--format` | `text` | `text` or `json`. |

Values are validated before anything is written. An unknown `--db`, `--queue`,
`--telemetry`, `--ai`, `--frontend`, `--templating`, or `--guard` value, a
frontend without `--web`, `--rbac` without `--auth` or a database, or a non-default
`--guard basic|file` without `--auth` fail with `error: ...` and exit 1:

```bash
hex init bad --frontend js --yes
```

```text
error: --frontend "js" requires --web
```

## Interactive prompts and `--yes`

Without `--yes`, `hex init` asks before writing. The flags above pre-select the
answers, so flags and prompts compose: passing `--web` starts with `web` already
toggled on, and what you leave selected in a multi-select wins over the flag.

| Prompt | Kind | Options |
|---|---|---|
| Go module path | input | the flag default |
| Binary name | input | the `--bin` value, else the project name |
| Database dialect | select | SQLite, Postgres, None |
| Framework components | multi-select | cache, cron, web, queue, telemetry, policy, i18n, featureflag, ai, auth, frontend-js, frontend-ts |
| Auth guard | select | session, basic, file (applied when auth is selected) |
| Frontend: styling | select | tailwind |
| Frontend: interactivity | select | alpine + htmx |
| Frontend: templating | select | Go `html/template`, Pug/Jade |
| Frontend: testing | select | vitest |
| Developer tooling | multi-select | editorconfig, lint, goreleaser, github |

Two behaviours the prompts impose:

- choosing a frontend turns `web` on, whether or not you also selected it;
- choosing `github` turns `goreleaser` on, because the workflow runs goreleaser.

The prompts have no REPL toggle, so `--repl=false` applies as given in
interactive runs too.

`--yes` skips all of it and uses the flags as given. CI, scripts, and agent
runs should always pass `--yes`.

## What it writes

The core files (the REPL-only entries are marked; see `--repl=false` below):

| Path | Contents |
|---|---|
| `main.go` | Boots the App, runs the command tree, shuts providers down, and exits with the command's status. |
| `app/boot.go` | Provider list in boot order, with the `// hex:providers` marker; when `--repl` is enabled, ends with `provider.ReplBindings()` and `provider.Repl()` so the REPL boots after every other provider. |
| `app/command/root.go` | Cobra root wired to the App, with `Seed(app)` wired above the `// hex:commands` marker; when `--repl` is enabled, mounts `replprovider.Command(app)` and `luaprovider.RunCommand(app)`. |
| `app/command/seed.go` | `Seed(app)` cobra command that runs `seeders.DatabaseSeeder` after Bootstrap has migrated; never seeds automatically on boot. |
| `app/build/build.go` | Build metadata for the generated `version` command. |
| `app/provider/config.go`, `log.go`, `lua.go` | Config, logging, and Lua runtime providers; `config.go` sources `luaprovider.Configs()` only when `--repl` is enabled, and enables the user override layer at `os.UserConfigDir()/<binary>` (`$XDG_CONFIG_HOME/<binary>` or `~/.config/<binary>` on Linux, `~/Library/Application Support/<binary>` on macOS, `%AppData%\<binary>` on Windows). |
| `app/provider/repl_bindings.go` | Lua module-bindings provider carrying the reserved `// hex:repl` marker. Omitted with `--repl=false`. |
| `app/provider/repl.go` | `Repl()` factory returning `repl/provider.Repl()`, the first-class REPL surface + hook-scope provider. Omitted with `--repl=false`. |
| `config/app.toml`, `config/schema.cue`, `config/config.go` | App config namespace, CUE constraints, embedded config tree. |
| `config/log.toml` | Published verbatim from the framework provider's embedded defaults. |
| `config/repl.toml` | Published verbatim from the Lua provider's embedded defaults. Omitted with `--repl=false`. |
| `justfile`, `.air.toml`, `.gitignore`, `.env.dist`, `README.md`, `AGENTS.md`, `go.mod` | Developer tooling and module definition. |
| `database/seeders/database_seeder.go` | App-owned `Deps` and `DatabaseSeeder` with the `// hex:seeders` marker for `hex make seeder` registrations; present even with `--db none`. |
| `domain/`, `infrastructure/`, `lib/` | Empty homes with `.gitkeep`, for domain logic, adapters, and local utilities. |

`--repl=false` omits the REPL/`run` surface from the core: no
`replprovider.Command(app)` or `luaprovider.RunCommand(app)` in
`app/command/root.go`, no `provider.Repl()` or `provider.ReplBindings()` in
`app/boot.go`, no `app/provider/repl.go` or `repl_bindings.go`, no
`config/repl.toml`, and no `luaprovider.Configs()` source in
`app/provider/config.go`. `provider.Lua()` and `app/provider/lua.go` stay
registered.

`--db sqlite|postgres` adds `app/provider/database.go`,
`config/database.toml`, `database/migrations.go`, and an initial
`database/migrations/00000000000000_init.{up,down}.sql` pair. `--db none`
omits them all; the `database/seeders/database_seeder.go` and
`app/command/seed.go` scaffold stays as a no-op until seeders are added.

For SQLite, `config/database.toml` leaves `database.dsn` empty and
`app/provider/database.go` sets `DefaultDSN` to `sqlite.DefaultPath(<binary>)`.
Boot resolves that to the OS per-user state directory — Linux
`$XDG_STATE_HOME/<binary>/<binary>.db` (or
`~/.local/state/<binary>/<binary>.db` when `XDG_STATE_HOME` is unset), macOS
`~/Library/Application Support/<binary>/<binary>.db`, Windows
`%LOCALAPPDATA%\<binary>\<binary>.db` — and creates the directory. No
repo-local `data/` directory is scaffolded. Set `database.dsn` in
`config/database.toml` to override the default. Postgres ships
`postgres://localhost:5432/<binary>?sslmode=disable`.

Each component adds its provider and, where the namespace needs per-app values,
its config:

| Component | Adds |
|---|---|
| `--web` | `app/provider/web.go`, `app/provider/routes.go` (`// hex:routes`), `app/controller/controller.go`, `config/server.toml` |
| `--cache` | `app/provider/cache.go`, `config/cache.toml` |
| `--cron` | `app/provider/cron.go` |
| `--queue memory` | `app/provider/queue.go`, `config/queue.toml` |
| `--telemetry stdout\|otlp` | `app/provider/telemetry.go`, `config/telemetry.toml` |
| `--ai openai\|anthropic` | `app/provider/ai.go`, `config/ai.toml` |
| `--policy` | `app/provider/policy.go`, `policy/rbac_model.conf`, `policy/rbac_policy.csv`, `policy/policy.go` |
| `--i18n` | `app/provider/i18n.go`, `locales/en/LC_MESSAGES/messages.po`, `locales/locales.go` |
| `--featureflag` | `app/provider/featureflag.go`, `flags/flags.yaml`, `flags/flags.go` |
| `--auth` | `domain/user/user.go`, `infrastructure/<dialect>/user_auth_repository.go`, `app/provider/auth.go`, `app/controller/auth.go`, `config/auth.toml`, `app/command/user/{root,create}.go`, `users`/`sessions` migrations (plus `config/users.htpasswd` and `.gitignore` entry for `--guard file`) |

`--frontend js` adds a no-build stack collocated under `web/`:
`web/package.json`, `web/biome.json`, `web/vitest.config.js`,
`web/resources/css/app.css`, `web/resources/js/app.js`, `web/resources/js/csrf.js`,
`web/views/{layouts/main.gotmpl,pages/home.gotmpl,views.go}`, `web/public/.gitkeep`,
`app/provider/{view,disk,frontend}.go`, `app/controller/home.go`, and
`config/disk.toml`. `--frontend ts` swaps the inline script for
`web/tsconfig.json`, `web/vite.config.js`, `web/resources/js/app.ts`, and
`web/resources/js/csrf.ts`, and a
later `just build-fe` writes `dist/web`. The generated `web/views/views.go`
uses `//go:embed all:*`, so templates and optional `.lua`/`.tl`/`.fnl`
template scripts at any depth are embedded.

`--auth` reuses the same auth generator as [[hex make|`hex make auth`]], wiring
app-owned auth code through the `// hex:providers`, `// hex:commands`,
`// hex:models`, and (with a frontend) `// hex:auth-forms` markers. The
generated `User` model hides `password_hash` from HTTP, Lua, CLI, and
JSON/YAML/TOML serialization and disables default CRUD actions;
`/login`, `/logout`, and `/me` are the only auth routes (no registration,
change-password, or reset UI), and `myapp user create` plus
`myapp key generate` are mounted by default. The session guard mounts
`hex/web/csrf` globally after session load and the optional auth guard, before
route guards; with `--frontend js|ts`, layouts include the CSRF meta tag, the
home page gains login/logout forms with hidden `_csrf` fields, and
`web/resources/js/csrf.*` ships the HTMX/fetch/XSRF helper. The generated
`User` stays role-free (no roles column, no `user_roles` table); `--rbac` adds
the managed path with an `authz_rules` migration, `app/provider/rbac.go`,
`[rbac]` config, RBAC Authorizer helpers, and `myapp rbac ...` CLI commands.
See [[Authorize requests with auth]], [[Manage roles with RBAC]],
[[RBAC management]], [[Auth]], and [[Threat model and security checklist]] for
flows, flags, guards, RBAC, and residual risks.

`--templating jade` keeps the same `web/` layout and asset contract but swaps
the starter `.gotmpl` files for `web/views/layouts/main.pug`,
`web/views/pages/home.pug`, and `web/views/partials/greeting.pug`. The generated
`app/provider/view.go` wires the FS-aware `jade.New(views.Files)` compiler and
registers `.pug` (canonical) and `.jade` (alias) preprocessors over the
embedded filesystem, so Pug `extends`/`include` resolve inside `web/views/`.
The default remains `gohtml`.

The frontend turns on the built-asset path, which adds two provider
registrations to `app/boot.go` beyond the view provider:

- `provider.Disk()` binds the `dist/web` disk from `config/disk.toml`; it is
  registered before `provider.Web()`, which resolves it during its own
  `Register`.
- `provider.Web()` gains `AssetsFrom` (the asset set mounted under `/assets`)
  and `Configure` (the `web/public` mount at `/`) above its
  `// hex:web-provider` marker.

Templates reference built files through `asset()` — `asset "css/app.css"` — so
no `/css`, `/js`, or `/vendor` URL is hard-coded. `web/public/` is
hand-authored source served at `/`; it is never build output. Everything under
`dist/` is generated and gitignored.

`--github` adds `.github/workflows/release.yml`.

## Marker comments

The scaffold plants the markers that [[hex make]] inserts above. They are the
generator contract, not documentation, and never get deleted:

| Marker | File | Written above by |
|---|---|---|
| `// hex:providers` | `app/boot.go` | `hex make provider`, `hex make lua --provider`, `hex make frontend` |
| `// hex:commands` | `app/command/root.go` | `hex make command`, `hex make lua` |
| `// hex:seeders` | `database/seeders/database_seeder.go` | `hex make seeder` |
| `// hex:routes` | `app/provider/routes.go` | `hex make controller` |
| `// hex:web-provider` | `app/provider/web.go` | `hex make frontend` |
| `// hex:repl` | `app/provider/repl_bindings.go` | nothing — bind Lua modules for the REPL by hand; UI hooks live in embedded `app/repl` scripts, which no generator creates. Omitted with `--repl=false`. |

A marker counts only as the first non-whitespace token on its own line. A
mention inside a doc comment is prose, and a generator that cannot find its
marker reports it rather than guessing a location.

## After init

Two steps turn the tree into a running service:

```bash
cd quickstart
go mod tidy
```

`go mod tidy` resolves the module graph; `go.mod` already pins the exact hex
version and the drivers the chosen dialect needs. A SQLite scaffold resolves
its empty `database.dsn` at boot to the OS per-user state directory and creates
that directory on first run; no repo-local `data/` directory is needed.

```bash
go run . serve
```

```text
2026/12/07 19:28:41 INFO db/provider: ready driver=sqlite
2026/12/07 19:28:41 INFO web: serving (press Ctrl+C to stop)
```

The server binds `:8080` from `config/server.toml` and answers
`GET /healthz` with `200`. `go run .` without a subcommand prints the command
tree and exits 0.

## Traps worth knowing

### Version pinning

`hex init` writes the version of the CLI binary into the project's `go.mod`. A
released binary writes its tag; a checkout writes a Go pseudo-version, which
does not exist on the module proxy:

```text
require github.com/jordanbrauer/hex v0.0.8-alpha.0.20261208155328-947315740fb1
```

If that commit is not published, `go mod tidy` fails to resolve it. Point the
require at your checkout while developing:

```bash
go mod edit -replace github.com/jordanbrauer/hex=/path/to/hex
go mod tidy
```

`go install ...@latest` is also a trap for a different reason: hex publishes
prerelease tags, and `@latest` ignores them, resolving to an old release whose
scaffold cannot resolve the framework. Install an explicit tag.

### `--force` is not a merge

Re-running `hex init` in a directory that already has a `go.mod` is refused:

```bash
hex init quickstart --yes
```

```text
error: /tmp/hextmp/quickstart already contains a go.mod (use --force to overwrite)
```

`--force` re-renders every scaffold file, overwriting edits in files it owns. It
does not delete files you added. Use it on a throwaway directory, not on a
project you have already edited.

### Database directory and DSN

SQLite's scaffold leaves `database.dsn` empty; boot resolves it through
`sqlite.DefaultPath(<binary>)` to the platform per-user state directory (Linux
`$XDG_STATE_HOME/<binary>/<binary>.db` or
`~/.local/state/<binary>/<binary>.db`, macOS
`~/Library/Application Support/<binary>/<binary>.db`, Windows
`%LOCALAPPDATA%\<binary>\<binary>.db`) and creates the directory. Set
`database.dsn` in `config/database.toml` to use an explicit path instead; its
parent directory must already exist, or SQLite fails with
`unable to open database file (14)`.

Postgres's DSN is `postgres://localhost:5432/<binary>?sslmode=disable`. Edit
`config/database.toml` to change either.

### Flags that need a partner

`--frontend` without `--web` is an error, `--github` implies `--goreleaser`, and
`--cron`, `--policy`, `--i18n`, and `--featureflag` write no `config/*.toml` of
their own — their defaults come from the framework packages at runtime. Delete a
key from a generated `config/*.toml` and the framework default still applies;
that layering is [[Configuration]]'s job.

## Previewing without writing

`--dry-run` prints every action and touches nothing. `--format json` emits the
same plan as data, which is what tooling and agents should consume:

```bash
hex init dryrun --db none --yes --dry-run
```

```text
would mkdir /tmp/hextmp/dryrun/
would create /tmp/hextmp/dryrun/main.go
would create /tmp/hextmp/dryrun/app/boot.go
...
```

```bash
hex init dryrun --db none --yes --dry-run --format json
```

```json
{
  "dry_run": true,
  "actions": [
    {
      "kind": "mkdir",
      "path": "/tmp/hextmp/dryrun"
    },
    {
      "kind": "create",
      "path": "/tmp/hextmp/dryrun/main.go"
    }
  ]
}
```

`kind` is one of `create`, `overwrite`, `wire`, `skip`, `mkdir`; `detail` is
present on `wire` and `skip` actions. The JSON envelope is the same for every
generating command except `hex make frontend`, which takes neither flag — see
[[hex make]].

## Where to go next

- [[hex make]] — add a domain, controller, provider, command, or Lua binding.
- [[Configuration]] — the config layering behind `config/*.toml` and `schema.cue`.
- [[Providers]] — what `app/boot.go` orders, and why the order matters.
- [[Install and scaffold your first project]] — the walkthrough version of this
  page, ending in a running route.
