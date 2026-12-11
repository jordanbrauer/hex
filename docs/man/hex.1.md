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
correctly-wired code for providers, domains, migrations, commands, adapters,
and controllers.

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
`app/command/root.go`, and `// hex:routes` in `app/provider/routes.go`. **Never
remove these markers**; they are how `hex make` finds where to register new
code.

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

The generated project is runnable immediately: it wires an app kernel, a
provider registry, config, logging, and an embedded Lua REPL, and drops the
`// hex:*` marker comments that `hex make` uses to auto-wire new code.

Developer tooling — `.editorconfig`, a `.golangci.yml` lint config, and a
`.goreleaser.yaml` release config — is scaffolded by default. Opt out with
`--editorconfig=false`, `--lint=false`, or `--goreleaser=false`. Pass `--github`
to also scaffold a `.github/workflows/release.yml` that runs goreleaser on
tag push (implies `--goreleaser`).

Usage:

```
hex init [name] [flags]
```

Options:

`--ai` *string*
:   AI provider: openai, anthropic, none (default "none")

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

`--styling` *string*
:   frontend styling: tailwind (default "tailwind")

`--telemetry` *string*
:   telemetry exporter: stdout, otlp, none (default "none")

`--templating` *string*
:   frontend templating: gohtml (default "gohtml")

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

# Scaffold into the current directory
hex init . --yes

# A batteries-on service: queue, cron, policy, i18n, flags, telemetry, AI
hex init myapp --web --queue memory --cron --policy --i18n \
  --featureflag --telemetry stdout --ai anthropic --yes

# Skip lint/goreleaser scaffolding; add a GitHub Actions release workflow
hex init myapp --lint=false --goreleaser=false --yes
hex init myapp --github --yes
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
  web/views/              Go html/template views (embedded)
  web/public/             hand-authored static files, served at / by web.Static
  config/disk.toml        the "disk.web" disk rooted at dist/web
  dist/web                build output (`just build-fe`), gitignored

Nothing is written to a root resources/ or public/ tree, and public/ is
never build output: `just build-fe` writes dist/web, which the web
provider mounts under /assets. Views reference files with asset(...),
e.g. asset("css/app.css"), rather than hard-coded /css, /js or /vendor
URLs.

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
  --templating    gohtml (default)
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
:   view engine: gohtml (default "gohtml")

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
via require(). Use `global x: T = v` in Teal mode to declare
variables that persist across lines.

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

## hex site

Serve and build documentation sites from markdown

Usage:

```
hex site
```

## hex site build

Render the documentation site to static files.

The whole site is rendered through the same theme and render path
`hex site serve` uses — index, every entry, section pages, tags, the A-Z
lexicon, stats (when the theme ships a stats template), and a 404 — plus
the theme's static assets, /search-index.json, and /graph.json. Output
goes to OUT (default "dist"). The build renders into a temporary tree
and swaps it in only on success, so stale pages from an earlier run never
survive and a failed build leaves the previous artifact untouched. An
existing OUT/assets directory is preserved: a docs frontend can build
straight into it, with no separate intermediate output. Serve the result
with any static file host; pages use root-relative links, so host it at
the domain root.

Flags:

  --out      output directory (default "dist")
  --theme    theme directory (default: site.toml theme, else <dir>/theme,
             else <dir>/../theme)
  --assets   built frontend directory copied into out/assets (default:
             site.toml assets, else <dir>/../public, else <dir>/public)

Theme and assets

A content tree carries its own layout when it wants one: site.toml may
set `theme` and `assets`, with paths relative to the content directory
(not the working directory):

  theme = "../theme"
  assets = "../public"

`hex site serve` resolves them by the same shared rule, so a project
that previews correctly builds correctly: the flag wins, then the
site.toml key, then the conventional sibling layout (<dir>/theme then
<dir>/../theme, <dir>/../public then <dir>/public). A project with no
theme anywhere is an error; a project with no built frontend is not —
with no assets directory, only the theme's own files are copied.

Assets are copied into OUT/assets in layers, later layers winning: the
previous build's assets/ directory is the base (that is what a docs
frontend building straight into OUT/assets leaves behind), this run's
theme assets refresh the files the theme owns, and a project frontend
resolved from --assets or site.toml overrides both. A project frontend
therefore stays authoritative over the theme's bundled files. Preserved
files are not pruned: a file the theme or frontend no longer emits stays
in OUT/assets until that directory is cleared.

graph.json is the site's link graph — every page as a node, every
resolved wikilink as a source/target edge — and is exactly what a served
site returns from /api/graph.

Search in the static build is client-side: search/index.html ships a
small inline script that loads /search-index.json and filters page
titles, summaries, and text.

Usage:

```
hex site build [dir] [flags]
```

Options:

`--assets` *string*
:   built frontend directory to copy into out/assets (default: site.toml assets, else <dir>/../public, else <dir>/public)

`--out` *string*
:   output directory (replaced after a successful build; an existing assets/ dir is preserved) (default "dist")

`--theme` *string*
:   theme directory (default: site.toml theme, else <dir>/theme, else <dir>/../theme)

`--title` *string*
:   site title (default: site.toml, else the humanized directory name)

Examples:

```sh
# Build ./content into ./dist
hex site build

# Build a docs tree to a custom output directory
hex site build ./docs --out public --title "hex docs"
```

## hex site serve

Boot a complete hex application in-process — config, web, search, and
site providers (plus mcp/provider with --mcp) — pointed at a tree of
markdown files, and serve it in the foreground until Ctrl+C.

Content is read from DIR (default "content"). Sections are discovered
from the first-level directories, and every page's title comes from its
frontmatter `title` (falling back to the filename). Wikilinks
([[Page Name]]) resolve across the whole tree; backlinks, tags, the A-Z
lexicon, a /stats report, and fulltext search come for free.

Flags override the generated site config:

  --title    site title (default: site.toml, else the humanized directory name)
  --theme    theme directory (default: site.toml theme, else <dir>/theme,
             else <dir>/../theme)
  --assets   built frontend directory served under /assets/ (default:
             site.toml assets, else <dir>/../public, else <dir>/public)
  --addr     listen address (default ":8080")
  --dev      watch content by default and serve assets uncached (for theme work)
  --watch    rebuild when content changes (default: on with --dev)
  --mcp      expose the site's read-only MCP tools on /mcp

Theme and assets

A content tree carries its own layout when it wants one: site.toml may
set `theme` and `assets`, with paths relative to the content directory
(not the working directory):

  theme = "../theme"
  assets = "../public"

Every input resolves the same way `hex site build` resolves it — one
shared path, so served and exported output cannot disagree: the flag
wins, then the site.toml key, then the conventional sibling layout
(<dir>/theme then <dir>/../theme, <dir>/../public then <dir>/public).
A project with no theme anywhere is an error; a project with no built
frontend is not — without an assets directory the theme's own files are
served and any /assets/ URL the frontend bundle would provide 404s.

Both are resolved once at startup, and --watch does not watch either: it
reloads the markdown content, so editing site.toml or moving the theme
and frontend directories needs a restart. Files inside the resolved
directories are not watched either: a rebuild that rewrites public/
shows up on reload, and theme templates are re-read on the next content
rebuild.

Live rebuilds

Assets are always served revalidating (no-cache) because their URLs are
not content-hashed yet, so theme/CSS edits show up on reload. With --watch
(or --dev, which turns it on unless --watch=false is
passed), the command polls the markdown tree's mtimes and sizes every
500ms. An edit starts a rebuild only after 300ms of quiet, so saving a
handful of files at once coalesces into one rebuild instead of several;
a burst that never goes quiet still rebuilds at least every 2 seconds.

Each rebuild re-renders the site and its search index and atomically
swaps them in behind the running routes, so in-flight requests finish
against the page they started with. Rebuilds log the number of files
changed and the resulting entry count. If a rebuild fails — malformed
frontmatter, for example — the error is logged and the previous site
keeps serving; fixing the file and saving again rebuilds normally.

Watching covers markdown edits, additions, and deletions. Sections (the
generated site config) and the theme/assets layout are resolved at
startup, so adding a new top-level section directory, moving the theme,
or editing site.toml needs a restart.

MCP tools

With --mcp, the command registers hex/mcp's provider in the site kernel
and exposes a streamable-HTTP MCP endpoint at /mcp (the path comes from
the mcp config namespace). The site provider mounts four read-only
tools on it:

  search_wiki     fulltext search, returning matching pages and snippets
  get_entry       one page by slug: title, summary, text, tags, links
  list_sections   the configured sections and their entry counts
  list_tags       every tag with how many pages carry it

Clients connect to http://<host>:<port>/mcp; the startup log prints
the endpoint when it is enabled. Without --mcp the site serves no MCP
endpoint and exposes no tools.

Usage:

```
hex site serve [dir] [flags]
```

Options:

`--addr` *string*
:   listen address (default ":8080")

`--assets` *string*
:   built frontend directory to serve under /assets/ (default: site.toml assets, else <dir>/../public, else <dir>/public)

`--dev`
:   disable asset hashing and caching

`--mcp`
:   expose the site's read-only MCP tools at the configured path (default "/mcp")

`--theme` *string*
:   theme directory (default: site.toml theme, else <dir>/theme, else <dir>/../theme)

`--title` *string*
:   site title (default: site.toml, else the humanized directory name)

`--watch`
:   rebuild on content changes (default: on with --dev)

Examples:

```sh
# Serve ./content on :8080
hex site serve

# Serve a docs tree from another directory on a custom port
hex site serve ./docs --addr :4000 --title "hex docs"

# Develop a theme without asset hashing or caching
hex site serve ./docs --dev

# Rebuild while editing content (keeps asset hashing/caching on)
hex site serve ./docs --watch

# Expose the site's read-only MCP tools at /mcp
hex site serve ./docs --mcp
```

# SEE ALSO

**hex**(3) for the embedded Lua API, **hex**(5) for the config
file formats, and **hex**(7) for the framework conventions guide.
