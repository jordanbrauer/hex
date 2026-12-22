<p align="center">
    <a href="https://github.com/jordanbrauer/hex/actions/workflows/ci.yml"><img alt="ci" src="https://github.com/jordanbrauer/hex/actions/workflows/ci.yml/badge.svg"></a>
    <a href="https://codecov.io/github/jordanbrauer/hex"><img alt="codecov" src="https://codecov.io/github/jordanbrauer/hex/graph/badge.svg?token=LVKM42O8FD"></a>
    <a href="https://pkg.go.dev/github.com/jordanbrauer/hex"><img alt="godoc" src="https://pkg.go.dev/badge/github.com/jordanbrauer/hex.svg"></a>
    <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

# hex

hex is a post-modern application framework for Go.

In concrete terms, that means hex supplies the foundational pieces of an
application — dependency injection, a provider lifecycle, an event bus, layered
configuration, structured logging, a database layer, an HTTP server, a view
engine, an embedded Lua runtime, queues, scheduling, policy, sessions,
telemetry, and testing tools — as separate packages behind coherent interfaces,
without dictating a single application shape. An application is assembled
explicitly: providers register bindings into a container, bootstrap in order,
and shut down in reverse. A domain layer of tagged Go structs (Models) defines
actions once and projects them onto HTTP/OpenAPI, Lua/REPL, CLI, and MCP
surfaces through a shared dispatcher. A scaffolding CLI generates the project
layout and individual pieces following the same conventions the runtime
enforces.

hex is for Go developers who want Laravel/Phoenix/Rails-style structure —
providers, conventions, generators, a REPL, and first-class scripting — without
leaving Go or adopting a monolithic framework. The CLI and framework packages
ship from one repository and one Go module, so the version that generated a
project is the version it imports.

hex is pre-1.0. Packages are stable in shape; minor breaking changes may land
before 1.0. Read release notes before upgrading.

## Orientation

- **App** — one per process. Owns the container, provider registry, and event
  bus. `hex.New()` constructs it; `Bootstrap` starts it; `Shutdown` stops it.
- **Container** — named bindings resolved by name with type-safe generics
  (`container.Make[*web.Server](app, "http")`).
- **Provider** — registers bindings in `Register`, opens resources in `Boot`,
  releases them in `Shutdown`. Shutdown runs in reverse registration order.
- **Model** — an ordinary Go struct with declarative tags in its own domain
  package, owning identity, fields, relations, validation, hooks, and a
  repository port. Default actions (`index`, `show`, `store`, `update`,
  `destroy`) and custom Go actions dispatch through one shared pipeline:
  validate, policy, transaction, before hook, handler, after hook, commit,
  after-commit/rollback.
- **CLI** — `hex init` scaffolds a project; `hex make` adds models, providers,
  controllers, migrations, commands, and other pieces. The generated app's own
  command tree provides `repl` and `run`, plus `serve` when HTTP is
  scaffolded.

## Install

The `hex` CLI scaffolds and generates projects:

```sh
brew tap jordanbrauer/hex https://github.com/jordanbrauer/hex
brew install jordanbrauer/hex/hex
```

or with the Go toolchain (releases are prerelease tags; install one
explicitly):

```sh
go install github.com/jordanbrauer/hex/cmd/hex@v0.0.8-alpha
```

The framework packages are imported by an application's `go.mod`:

```sh
go get github.com/jordanbrauer/hex@v0.0.8-alpha
```

`hex init` writes the correct require line, and `hex make` adds subpackages as
needed. Requirements: Go 1.26 or newer; no cgo in the base install (SQLite uses
`modernc.org/sqlite`).

## Quick start

```sh
hex init myapp --db sqlite --web --yes
cd myapp
go mod tidy
go run . serve
```

The server listens on `:8080`. `hex init --help` lists component flags,
including `--auth`, `--guard`, `--rbac`, `--frontend`, `--queue`, `--cron`,
`--cache`, `--policy`, `--i18n`, `--featureflag`, `--ai`, and `--telemetry`.

Authentication can be scaffolded at creation or later with `hex make auth`:

```sh
hex init myapp --auth --frontend ts --yes
cd myapp
go mod tidy
printf 'secret\n' | go run . user create --email alice@example.com --password-stdin
go run . serve
```

## Packages

The module is a single Go module. Each concern lives in a top-level package,
with optional `provider`, `lua`, and driver subpackages beside it.

| Area | Top-level packages |
|---|---|
| Kernel and wiring | `hex` (root), `container`, `provider`, `cli`, `env`, `config`, `build` |
| Domain models | `model` |
| Web and rendering | `web`, `view`, `asset`, `content`, `site`, `tui` |
| Data and storage | `db`, `cache`, `disk`, `search` |
| Security | `auth`, `session`, `crypt`, `hash`, `policy`, `ratelimit` |
| Scripting and REPL | `lua`, `repl` |
| Background work | `events`, `queue`, `cron`, `pool`, `retry` |
| Observability and integration | `log`, `telemetry`, `mcp`, `ai`, `i18n`, `featureflag`, `validate`, `httpx`, `str`, `clock`, `id`, `errors` |
| Testing | `bdd`, `webtest`, `hextest` |
| CLI and generation | `cmd/hex`, `gen` |

## Documentation

Documentation lives in `docs/wiki/` and covers installation, application
structure, the model-first workflow, authentication and RBAC, sessions,
secrets and app keys, databases, events and queues, Lua scripting and the
REPL, error handling, acceptance testing, docs sites, and security
boundaries. The wiki is organised into five sections in `docs/wiki/content/`:
start, guides, concepts, reference, and operations. `concepts/index.md` is the
core vocabulary — App, Container, Binding, Provider, Bootstrap — and
`reference/` has one page per package (for example `reference/hash.md` for
`hex/hash`, `reference/gen.md` for `hex/gen`, and `reference/cli/gen.md` for
the `hex gen` command group). The authoring rules and section table live in the
docs style guide, `docs/wiki/content/reference/style-guide.md`.

## Examples

Runnable apps under [`examples/`](./examples):

- [`examples/parity`](./examples/parity) — the canonical typical-app fixture:
  layered config with user overrides and source prefixes, SQLite migrations and
  seeders/factories, model CRUD with queries/relations/policy/hooks, session
  auth and CSRF, cache, local-disk uploads, a queued job, cron, events,
  HTTP/OpenAPI/Lua/CLI/MCP projections, REPL, and a browser smoke test.
- [`examples/widgets`](./examples/widgets) — a consumer app with a `Widget`
  model, repository port, SQLite adapter, raw SQL migration, model
  catalog/dispatcher wiring, HTTP/OpenAPI projection, and Lua/REPL projection
  with Teal stubs.
- [`examples/bare-hex-app`](./examples/bare-hex-app) — minimal app layout
  (`main.go` and `app/` only) with the baseline `run`, `repl`, and `version`
  commands.
- [`examples/swapi`](./examples/swapi) — a scaffolded Star Wars API demo backed
  by SQLite.
- [`examples/pug`](./examples/pug) — server-rendered Pug page with HTMX and
  Alpine, a Vite frontend, and no Lua template scripts.
- [`examples/jade-lua`](./examples/jade-lua) — the same shape with greeting
  data and functions supplied by a Lua file.
- [`examples/wiki`](./examples/wiki) — a documentation site built and previewed
  by `hex gen docs`, with frontmatter, wikilinks, callouts, tags, theming, and
  a frontend project.
- [`examples/ai-lua`](./examples/ai-lua) — boots `hex/ai` and `hex/lua` and
  runs Lua scripts that call an LLM through the `ai` module.

## Development

Every pull request runs `just check`: formatting, `go vet`, `golangci-lint`,
generated-stub and manpage drift checks, the race-enabled unit suite, and the
example modules under `examples/`. Other recipes include `just test`,
`just race`, `just arch`, `just examples`, `just docs-site`, and
`just test-integration` (Postgres; see `CONTRIBUTING.md`).

## Contributing

Pull requests are welcome. Read [`CONTRIBUTING.md`](./CONTRIBUTING.md) for
setup and conventions, [`SECURITY.md`](./SECURITY.md) for reporting
vulnerabilities, and [`CODE_OF_CONDUCT.md`](./CODE_OF_CONDUCT.md).

## License

hex is MIT-licensed — see [`LICENSE`](./LICENSE). Vendored third-party code
(Teal, Fennel, and the Lua compatibility shims) carries its own notices under
`lua/{teal,fennel}/` and in [`THIRD_PARTY_NOTICES.md`](./THIRD_PARTY_NOTICES.md).
