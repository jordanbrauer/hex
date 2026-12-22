---
title: What hex is
summary: "The mental model behind hex: an App, a Container, providers with a lifecycle, a Model/action domain layer, and a CLI that scaffolds and wires them."
aliases: [start here, overview, introduction, what is hex, welcome, hex documentation]
tags: [start, architecture]
verified_until: 2027-06-08
---

# What hex is

hex is an opinionated Go application framework, plus the `hex` CLI that
scaffolds projects for it. The CLI and the framework packages ship from one
repository and one Go module, so the version that generated your project is
the version it imports.

hex is pre-1.0. The packages are stable in shape, but minor breaking changes
can still land before a 1.0 tag; read the release notes before upgrading a
project.

The framework does not write your business logic. It gives every app the same
starting line — dependency injection, an ordered provider lifecycle, layered
config, structured logs, an HTTP stack, a database with migrations, and an
embedded Lua runtime — so you can spend your time on the domain instead of
the wiring.

## The mental model

Five ideas explain most of hex.

- **App** — one per process. It owns the Container, the provider Registry,
  and the event bus. `hex.New()` builds one, `Bootstrap` starts it, and
  `Shutdown` stops it. See [[App]] and the [[Core concepts]] index.
- **Container** — named bindings, resolved by name with type-safe generics:
  `container.Make[*web.Server](app, "http")`. A Binding is either transient or
  a singleton cached after its first resolution.
- **Provider** — a struct that registers bindings and owns a resource. Every
  provider runs `Register`, then `Boot`; a provider that owns a resource
  implements `Shutdown` to release it.
- **Model** — an ordinary Go struct with declarative tags in its own domain
  package, with a repository port, default CRUD plus custom actions, hooks,
  transactions, and a shared dispatcher. HTTP/OpenAPI, Lua/REPL, CLI, and MCP
  are projections over the same action catalog; `hex make model` scaffolds the
  domain/model/port/migration wiring.
- **CLI** — `hex init` scaffolds a project, `hex make` generates and wires
  code into it, and the app's own command tree (`serve`, `repl`, `run`) starts
  it.

## The provider lifecycle

`Register` binds factories into the Container. It is cheap and does no I/O, so
it can run before anything else exists. `Boot` does the expensive work: opens
the database, runs migrations, starts the HTTP listener, spawns workers.
`Shutdown` releases those resources in reverse registration order, which means
a provider may rely on anything registered before it.

The scaffolded `app/boot.go` is the whole registry, in execution order:

```go
func Boot(kernel *hex.App) error {
	log.Init()

	return kernel.Register(
		provider.Config(),
		provider.Log(),
		provider.Lua(),
		provider.Database(),
		provider.Web(),
		&provider.Routes{},
		provider.ReplBindings(),
		// hex:providers

		// Repl boots last so it sees every Lua module, catalog, and hook.
		provider.Repl(),
	)
}
```

`main` calls `app.Bootstrap` once and then executes the command tree. The
`// hex:providers` marker is where `hex make provider` inserts
a new registration; `// hex:commands` in `app/command/root.go` and
`// hex:routes` in `app/provider/routes.go` do the same job for commands and
routes. That is why generated code arrives already wired: the generator edits
above the marker instead of asking you to remember the placement.

## What ships

The framework is a set of small packages that compose. Grouped by concern:

- **Runtime and wiring** — the App (`hex`), `container`, `provider`, `config`,
  `log`, `env`, `build`.
- **HTTP and views** — `web` (Echo) with middleware and health probes, `view`
  with Go templates, first-class Markdown pages, strict YAML frontmatter,
  Jade/Pug support, and directory-scoped Lua/Teal/Fennel template scripts,
  `asset`, `httpx`, `validate`.
- **Data and domain** — `model` (schemas, actions, hooks, transactions,
  dispatcher), `model/provider`, and the package-only HTTP/OpenAPI, Lua, CLI,
  and MCP projections; `db` with SQLite and Postgres drivers plus migrations,
  `cache`, `disk` for named filesystems, `queue` with jobs, `pool`, `cron`.
- **Cross-cutting** — `events` (an in-process event bus), `policy` (Casbin),
  `i18n`, `featureflag`, `telemetry` (OpenTelemetry), `retry`, `ratelimit`.
- **Scripting and console** — an embedded `lua` runtime for Lua, Teal, and
  Fennel, typed module bindings, the first-class `repl` console and embeddable
  component, and server-side template scripts for views and themes.
- **Testing** — `bdd` for Gherkin features, `webtest` for HTTP and DOM
  assertions, `webtest/browser` (chromedp) for real-browser JavaScript
  acceptance, and `hextest` for booting an app inside a test.
- **Content and sites** — `content` (a compatibility facade over `view`'s
  page loader), `search`, and `site`, the docs profile that builds this
  documentation, plus `mcp` transports and `ai` for LLM-backed agents.
- **Tooling** — the `hex` CLI in `cmd/hex`, [[Artifact generation|gen]] for
  the manpages and Teal stubs generated from it, and the `tui` terminal
  primitives/markup layout DSL.
- **Small utilities** — [[Clock|clock]], [[Identifiers|id]], `errors`,
  [[Hashing|hash]], [[String helpers|str]], and the rest of the helper
  packages.

## This site

The documentation you are reading is static content in the hex repository
(`docs/wiki/content/`), built and served by the framework's own `site` engine —
the same relationship `docs/man/` has with the CLI's manpages. `just docs-site`
builds it with a freshly built `hex` binary; the site is a release artifact and
is never embedded in the framework binary
(`docs/adr/0023-frontend-is-generator-scaffolding.md`). Architecture decisions
live in `docs/adr/`, rendered by any site you point at them; they are
deliberately not part of this content tree.

## Where to go next

- [[Install and scaffold your first project]] — install the CLI, run
  `hex init`, and serve the result.
- [[Build a model-first app]] — generate a model, wire its repository port and
  catalog, and project its actions onto HTTP/OpenAPI, Lua/REPL, CLI, and MCP.
- [Guides](/guides/) — task walkthroughs, starting with a small web app built
  on the scaffold: controllers, views, assets, and a test.
- [[Core concepts]] — App, Container, Binding, Provider, and Bootstrap in one
  place, with links into the reference.
- [App](/reference/app) — the App, the Container, providers, and the rest of
  the vocabulary in depth.
- [Reference](/reference/) — package-by-package and CLI reference, including
  every `hex init` and `hex make` flag. Start with [[Model]], [[CLI]],
  [[hex init]], and [[hex make]].
- [Operations](/operations/) — running hex for real: releases, telemetry,
  security.
- [[REPL]], [[REPL Lua hooks]], and [[Lua bindings]] — console into a booted
  app, extend its UI with `require("repl")`, and expose your own packages to
  Lua and Teal.
- [[Template scripts]] — colocate Lua, Teal, and Fennel helpers with your
  views; [[Lua template scripts]] is the reference.
- [[Site hooks]] — extend the build pipeline of the docs profile that renders
  this site, through Go or Lua scripts.
- [[Releasing hex]] — how a hex release is cut, published, and installed.
