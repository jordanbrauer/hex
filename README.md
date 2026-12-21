<p align="center">
    <a href="https://github.com/jordanbrauer/hex/actions/workflows/ci.yml"><img alt="ci" src="https://github.com/jordanbrauer/hex/actions/workflows/ci.yml/badge.svg"></a>
    <a href="https://codecov.io/github/jordanbrauer/hex"><img alt="codecov" src="https://codecov.io/github/jordanbrauer/hex/graph/badge.svg?token=LVKM42O8FD"></a>
    <a href="https://pkg.go.dev/github.com/jordanbrauer/hex"><img alt="godoc" src="https://pkg.go.dev/badge/github.com/jordanbrauer/hex.svg"></a>
    <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

# hex

**An opinionated Go application framework.**

hex is an IoC container, service providers with a proper lifecycle, a
typed event bus, layered config, structured logging, an HTTP server, a
view engine, an embedded Lua runtime, a queue, a scheduler, a policy
engine, feature flags, i18n, and telemetry — behind coherent interfaces
that compose. Its model-first domain layer turns ordinary Go structs
with declarative tags into models, actions, repository ports, hooks, and
transactions projected onto HTTP/OpenAPI, Lua/REPL, CLI, and MCP. A
scaffolding CLI generates full projects and individual pieces (models,
providers, controllers, migrations, commands) following the same
conventions the framework enforces at runtime.

Write your business logic. Let hex handle the rest.

## Install

hex has two install paths depending on what you want.

**The `hex` CLI scaffolder** — for creating new projects and generating
code:

```sh
# Homebrew (macOS + Linux, recommended):
brew tap jordanbrauer/hex https://github.com/jordanbrauer/hex
brew install jordanbrauer/hex/hex

# Or via the Go toolchain (pin the current release tag; @latest resolves to an old version):
go install github.com/jordanbrauer/hex/cmd/hex@v0.0.8-alpha
```

**The framework packages** — imported by your app's `go.mod`:

```sh
go get github.com/jordanbrauer/hex@latest
```

You almost never do this by hand — `hex init` generates a `go.mod` with
the right require line, and `hex make` adds any subpackages your
choices pull in.

Scaffold a new project:

```sh
hex init myproject --db sqlite --web
cd myproject
go run . serve
```

Add generated session/password auth (`--guard file` for htpasswd demos, add
`--rbac` for optional managed RBAC with neutral `authz_rules` storage,
`hex make auth` to add it later; add `--frontend ts` or `js` for CSRF-wired
views/forms and the HTMX/fetch CSRF helper):

```sh
hex init myapp --auth --frontend ts --yes
cd myapp && go mod tidy
printf 'secret\n' | go run . user create --email alice@example.com --password-stdin
go run . serve
```

Point a browser at <http://localhost:8080>.

## What's in the box

| Concern | Package |
|---|---|
| App kernel + bootstrap | [`hex`](./) |
| IoC container | [`container`](./container) |
| Service providers | [`provider`](./provider) |
| Domain models, actions + projections | [`model`](./model), [`model/provider`](./model/provider), [`model/http`](./model/http), [`model/openapi`](./model/openapi) (Echo/OpenAPI 3.1, no Huma), [`model/lua`](./model/lua), [`model/lua/provider`](./model/lua/provider), [`model/mcp`](./model/mcp), [`model/cli`](./model/cli), [`model/authz`](./model/authz) |
| Typed event bus | [`events`](./events) |
| Layered config (TOML + CUE + env) | [`config`](./config) |
| Database + migrations | [`db`](./db), [`db/sqlite`](./db/sqlite), [`db/postgres`](./db/postgres) |
| Structured logging | [`log`](./log) |
| Cobra CLI scaffolding | [`cli`](./cli) |
| HTTP server + middleware, security headers, CSRF | [`web`](./web), [`web/csrf`](./web/csrf) |
| View engine + unified page pipeline (Go tmpl / Markdown pages / frontmatter / Jade) | [`view`](./view), [`view/md`](./view/md) (compatibility adapter), [`view/jade`](./view/jade), [`view/lua`](./view/lua) (Lua/Teal/Fennel template scripts) |
| Embedded Lua (Lua / Teal / Fennel) + evaluation | [`lua`](./lua), [`lua/conv`](./lua/conv), [`lua/teal`](./lua/teal), [`lua/fennel`](./lua/fennel), [`lua/repl`](./lua/repl) (evaluation/session adapter) |
| REPL/TUI surface, embeddable component, Lua UI hooks | [`repl`](./repl), [`repl/lua`](./repl/lua), [`repl/provider`](./repl/provider) |
| Cache (memory, extensible) | [`cache`](./cache), [`cache/memory`](./cache/memory) |
| Queue + jobs (memory, sqlite) | [`queue`](./queue), [`queue/memory`](./queue/memory), [`queue/sqlite`](./queue/sqlite), [`queue/jobs`](./queue/jobs) |
| Cron scheduler | [`cron`](./cron) |
| Multi-backend filesystem | [`disk`](./disk), [`disk/local`](./disk/local) |
| Worker pool | [`pool`](./pool) |
| Authorisation policy (Casbin wrapper, memory/file/FS adapters, neutral SQL `authz_rules`) | [`policy`](./policy), [`policy/sql`](./policy/sql) |
| Auth core + guards/providers (session/basic HTTP middleware, htpasswd file provider, config/provider wiring, login throttle, optional managed RBAC service/provider) | [`auth`](./auth), [`auth/http`](./auth/http), [`auth/basic`](./auth/basic), [`auth/file`](./auth/file), [`auth/provider`](./auth/provider), [`auth/rbac`](./auth/rbac), [`auth/rbac/provider`](./auth/rbac/provider) |
| Internationalisation | [`i18n`](./i18n) |
| Feature flags | [`featureflag`](./featureflag) |
| Authenticated encryption (AES-256-GCM keyring, rotation, key command) | [`crypt`](./crypt), [`crypt/provider`](./crypt/provider) |
| Server-side sessions (file + SQL stores, HTTP cookie middleware, provider selection) | [`session`](./session), [`session/file`](./session/file), [`session/sql`](./session/sql), [`session/http`](./session/http), [`session/provider`](./session/provider) |
| OpenTelemetry | [`telemetry`](./telemetry) |
| BDD / Gherkin testing | [`bdd`](./bdd), [`bdd/lua`](./bdd/lua) |
| Web-app testing (HTTP + DOM, real browser via chromedp) | [`webtest`](./webtest), [`webtest/bdd`](./webtest/bdd), [`webtest/lua`](./webtest/lua), [`webtest/browser`](./webtest/browser), [`webtest/browser/chromedp`](./webtest/browser/chromedp), [`webtest/browser/lua`](./webtest/browser/lua), [`webtest/bdd/browser`](./webtest/bdd/browser) |
| App bootstrapping in tests | [`hextest`](./hextest) |
| Content compatibility facade over `view`'s page loader | [`content`](./content), [`content/provider`](./content/provider) |
| Fulltext search (memory, sqlite FTS5) | [`search`](./search), [`search/memory`](./search/memory), [`search/sqlite`](./search/sqlite) |
| MCP transport (streamable HTTP) | [`mcp`](./mcp), [`mcp/provider`](./mcp/provider) |
| Frontend asset serving + `asset()` resolution | [`asset`](./asset) |
| LLM agent wrapper (Anthropic/OpenAI factories) | [`ai`](./ai), [`ai/provider`](./ai/provider) |
| Documentation/site engine + `hex gen docs` | [`site`](./site), [`site/theme`](./site/theme), [`site/render`](./site/render), [`site/provider`](./site/provider), [`site/lua`](./site/lua), [`site/export`](./site/export), [`site/preview`](./site/preview), [`site/sitecfg`](./site/sitecfg) |
| TUI primitives, inline markup, layout DSL, console/renderer | [`tui`](./tui), [`tui/markup`](./tui/markup), [`tui/console`](./tui/console) |
| Small utilities | [`str`](./str), [`clock`](./clock), [`id`](./id), [`errors`](./errors), [`errors/lua`](./errors/lua), [`hash`](./hash), [`retry`](./retry), [`ratelimit`](./ratelimit), [`httpx`](./httpx), [`validate`](./validate), [`env`](./env), [`build`](./build) |
| Scaffolder CLI | [`cmd/hex`](./cmd/hex) |
| Generated artifacts (manpages, Teal stubs, docs site) + `gen man`/`gen lua`/`gen docs` | [`gen`](./gen), [`gen/framework`](./gen/framework) |

## A quick tour

**Bootstrap an app.**

```go
package main

import (
    "context"
    "os"

    "github.com/jordanbrauer/hex"
    hexcli "github.com/jordanbrauer/hex/cli"
    hexlog "github.com/jordanbrauer/hex/log"

    "myproject/app"
    "myproject/app/command"
)

func main() {
    hexlog.Init()

    kernel := hex.New()
    if err := app.Boot(kernel); err != nil {
        hexlog.Fatal("register providers", "error", err)
    }

    ctx := context.Background()
    if err := kernel.Bootstrap(ctx); err != nil {
        hexlog.Fatal("bootstrap", "error", err)
    }
    defer func() { _ = kernel.Shutdown(ctx) }()

    os.Exit(hexcli.Execute(command.Root(kernel)))
}
```

**Write a service provider.**

```go
type Users struct{ provider.Base }

func (p *Users) Register(app provider.Application) error {
    app.Singleton("users", func(c *container.Container) (any, error) {
        db, err := container.Make[*sql.DB](c, "db")
        if err != nil {
            return nil, err
        }
        return NewUserService(db), nil
    })
    return nil
}
```

**Test a route end-to-end.**

```go
client := webtest.New(t, app)

client.Get("/dashboard").
    StatusIs(200).
    See("Welcome, Alice").
    Find(".user-card").HasClass("active").
    Find("button").Count(3)
```

**Define a model; project its actions.**

A **Model** is an ordinary Go struct with declarative tags in its own domain
package. It owns identity, fields, relations, validation, hooks, and a
repository port. Default actions (`index`, `show`, `store`, `update`,
`destroy`) plus custom Go actions dispatch through one shared dispatcher, so
validation, policy, hooks, transactions, and errors behave the same on every
surface:

```go
package widget

import "time"

// Widget is a hex model persisted in the widgets table.
type Widget struct {
    ID         string    `model:"primary" httpx:"id" lua:"id" db:"id"`
    Name       string    `httpx:"name" lua:"name" db:"name" validate:"required,min=2"`
    PriceCents int       `httpx:"price_cents" lua:"price_cents" db:"price_cents" validate:"min=0"`
    Secret     string    `httpx:"-" lua:"-" db:"secret"`
    CreatedAt  time.Time `model:"readonly" httpx:"created_at" lua:"created_at" db:"created_at"`
}
```

Register it with `model.Define[Widget](...)` in your app's model catalog
provider and scaffold the domain/port/migration wiring with
`hex make model widget`. Persistence adapters live in
`infrastructure/<dialect>/`; raw SQL migrations remain standalone files.
Projections are package-only: `hex/model/http` mounts Echo routes and serves
programmatic OpenAPI 3.1 at `/openapi.json` (no Huma, no DTO codegen),
`hex/model/lua` installs Lua/REPL modules with Teal stubs, `hex/model/cli`
builds Cobra commands, and `hex/model/mcp` registers model-action tools on
`hex/mcp`. See [`examples/widgets`](./examples/widgets) and the
[model guide](./docs/wiki/content/guides/model-first-app.md).

## Examples

Runnable example apps under [`examples/`](./examples):

- [`examples/widgets`](./examples/widgets) — a self-contained consumer app
  owning its own `Widget` model, repository port, SQLite adapter, raw SQL
  migration, model catalog/dispatcher wiring, Echo HTTP/OpenAPI projection,
  and Lua/REPL projection with generated Teal stubs.
- [`examples/bare-hex-app`](./examples/bare-hex-app) — the structural
  floor of a hex app: `main.go` and `app/` only — no config, no docs, no
  dev tooling, no empty placeholder directories. `Lua` and `Repl`
  providers back the baseline `run`/`repl`/`version` commands every hex
  app gets for free.
- [`examples/swapi`](./examples/swapi) — a Star Wars API demo, scaffolded
  via `hex init`, serving the classic SWAPI dataset out of a SQLite file.
- [`examples/pug`](./examples/pug) — the Pug + HTMX + Alpine hello world: a
  server-rendered Pug page, a feature mixin, an Alpine counter/toggle, and a
  self-updating HTMX time component rendered from its own Pug template, with a
  Vite-bundled frontend. No Lua template scripts.
- [`examples/jade-lua`](./examples/jade-lua) — the same hello-world shape with
  a root `.lua` data file driving the greeting, for when template data/functions
  belong in Lua rather than Go.
- [`examples/wiki`](./examples/wiki) — a complete documentation site
  (content + brand theme, no Go code) built and previewed by `hex gen docs`:
  frontmatter structure, wikilinks, callouts, infoboxes, freshness,
  tags, theming, and its own frontend project (⌘K command palette over
  FlexSearch, theme toggle, code copy, TOC scroll-spy, random-page link) —
  generated once with `hex make frontend`, then hand-owned. The canonical
  demo of the site engine.
- [`examples/ai-lua`](./examples/ai-lua) — a minimal app that boots
  `hex/ai` + `hex/lua` and executes Lua scripts that call an LLM through
  the `ai` module.

## Documentation

- [`.backlog/docs/doc-1 - Hex-Framework-Plan.md`](./.backlog/docs/doc-1%20-%20Hex-Framework-Plan.md)
  — the framework's scope and package roster (tracked in the project
  backlog).
- `just docs-site` — build this repository's own documentation site
  (docs/wiki: content + theme + frontend project) with the built binary
  and verify the artifact; CI runs it on every push to main and every
  pull request, and the release workflow attaches a tagged tarball to
  the GitHub Release. The site is a release artifact, never embedded and
  never deployed to Pages (ADR-0023). A consumer app gets its own starter
  source with `hex make docs`, then builds it with `hex gen docs`.
- [`docs/adr/`](./docs/adr) — architecture decisions, numbered and
  written in past tense. Read the ADR covering the area you're touching
  before changing it.
- [`docs/wiki/content/reference/model.md`](./docs/wiki/content/reference/model.md)
  — the Model/action/repository reference, plus the
  [`Build a model-first app`](./docs/wiki/content/guides/model-first-app.md)
  guide and the model HTTP/OpenAPI, Lua, CLI, and MCP projection references.
- [`docs/wiki/content/guides/authentication.md`](./docs/wiki/content/guides/authentication.md)
  — the auth/security guide: principals, provider ports, session/Basic guards,
  htpasswd files, login throttle, typed collection/resource abilities, CSRF,
  and the generated auth scaffold; references are under
  [`docs/wiki/content/reference/`](./docs/wiki/content/reference/)
  (`auth`, `session`, `csrf`, `crypt`, `model/authz`, `web`).
- [`docs/wiki/content/operations/threat-model.md`](./docs/wiki/content/operations/threat-model.md)
  — the auth/security threat model: protected assets, trust boundaries,
  implemented controls, residual risks, deferred features, and the security
  checklist for session/CSRF/auth/authz/crypt/HTTP boundaries.
- [`docs/wiki/content/guides/sessions.md`](./docs/wiki/content/guides/sessions.md)
  and
  [`docs/wiki/content/guides/secrets-and-app-keys.md`](./docs/wiki/content/guides/secrets-and-app-keys.md)
  — server-side session stores/rotation and AEAD keyring/key generation
  walkthroughs.
- [`docs/wiki/content/guides/error-handling.md`](./docs/wiki/content/guides/error-handling.md)
  — the error-handling guide: domain errors, attrs/templates, envelope and
  visibility, custom HTTP mapping/renderer/reporter, Lua `require("errors")`,
  panic boundaries, and boundary log/telemetry reporting conventions.
- [`docs/wiki/content/guides/acceptance-testing.md`](./docs/wiki/content/guides/acceptance-testing.md)
  — the Lua/Teal acceptance-testing guide: test-owned Gherkin suites, global
  Given/When/Then/Step DSL, page objects, actions, and HTTP/browser tiers.
- [`docs/wiki/content/reference/repl.md`](./docs/wiki/content/reference/repl.md)
  — first-class REPL/TUI reference: embeddable component, provider wiring,
  colon commands, HUD, browser panel, and boundaries.
- [`docs/wiki/content/reference/tui.md`](./docs/wiki/content/reference/tui.md)
  — generic `hex/tui` primitives, inline markup, and the slot-based layout DSL.
- [`docs/wiki/content/reference/lua/repl-hooks.md`](./docs/wiki/content/reference/lua/repl-hooks.md)
  — `require("repl")` UI hooks, embedded `app/repl` script loading, and the
  Lua evaluation adapter.
- [`.backlog/docs/`](./.backlog/docs) — planning docs and design docs for
  work-in-flight proposals, tracked alongside tasks in the backlog.
- [`CONTEXT.md`](./CONTEXT.md) — hex-specific vocabulary (App, Container,
  Binding, Provider, Bootstrap, Disk, Cache, Job, Pool, …). Use this
  vocabulary in code and prose.

## Requirements

- Go 1.26 or newer.
- No cgo requirements in the base install. SQLite uses
  `modernc.org/sqlite` (pure Go), so cross-compilation from macOS to
  Linux "just works".

## Contributing

Pull requests welcome. Read [`CONTRIBUTING.md`](./CONTRIBUTING.md) for
the process and [`AGENTS.md`](./AGENTS.md) if you're an AI coding agent
touching the codebase.

Every PR must pass `just check` — `gofmt`, `go vet`, `golangci-lint`,
the race-enabled test suite, and the example apps under `examples/`
(`just examples`, which builds, vets and tests each example module).
CI mirrors that gate.

## Status

hex is pre-1.0. The core packages are stable in shape; minor breaking
changes may still land ahead of a 1.0 tag. Watch the repository or
subscribe to release notifications if you're building on top of it.

## Inspiration & references

hex stands on the shoulders of many prior frameworks and libraries.
Direct influences:

- **[Laravel](https://laravel.com)** — the service container, service
  provider lifecycle, and artisan-style scaffolder.
- **[Phoenix](https://phoenixframework.org)** — the runtime environment
  as a first-class concept, the layered supervisor tree feel of the
  provider registry, and channel-flavoured event bus semantics.
- **[Ruby on Rails](https://rubyonrails.org)** — convention over
  configuration, generators, and the "one canonical place for each
  concern" project layout.
- **[Hugo](https://gohugo.io)** — proof that Go can carry an opinionated
  framework with a great CLI.
- **[Algernon](https://algernon.roboticoverlords.org)** — a Go web server
  that embeds gopher-lua alongside markdown and templates, and did the
  gopher-lua ↔ Go-modules dance long before hex.

Notable Go libraries hex builds on:

- [`labstack/echo`](https://github.com/labstack/echo) — HTTP routing and
  middleware.
- [`spf13/cobra`](https://github.com/spf13/cobra) and
  [`spf13/viper`](https://github.com/spf13/viper) — CLI and config.
- [`charmbracelet/log`](https://github.com/charmbracelet/log) and the
  wider [charm](https://charm.sh) TUI ecosystem.
- [`yuin/gopher-lua`](https://github.com/yuin/gopher-lua) — the embedded
  Lua VM, plus [Teal](https://github.com/teal-language/tl) and
  [Fennel](https://fennel-lang.org) on top of it.
- [`casbin/casbin`](https://github.com/casbin/casbin) — the authorisation
  model.
- [`golang-migrate/migrate`](https://github.com/golang-migrate/migrate)
  — database migrations.
- [`cuelang.org/go`](https://cuelang.org) — config schema validation.

Full list of dependencies and the ADR that motivated each wrapping
decision is in [`docs/adr/`](./docs/adr).

## License

hex is MIT-licensed — see [`LICENSE`](./LICENSE).

Several third-party projects are vendored into the tree (the Fennel
compiler, the Teal compiler, and the algernon-patched Lua 5.2 compat
shims that let Teal run inside gopher-lua). Their own licenses and
notices live alongside their source under `lua/{fennel,teal}/` and
are indexed by [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md).
If you redistribute hex, you must carry those notices with you.
