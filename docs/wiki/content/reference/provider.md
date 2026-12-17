---
title: Providers
summary: "The service-provider contract: Register binds, Boot opens resources, Shutdown releases them, and the registry enforces ordering and rollback."
aliases: [provider, service provider, provider lifecycle, Register, Boot, Shutdown, provider registry]
tags: [reference, runtime]
verified_until: 2027-06-08
infobox:
  package: "`hex/provider`"
  related: "[[App]], [[Container]], [[Logging]], [[Model]]"
---

# Providers

A **Provider** is the unit of application assembly. It binds services into the
[[Container]] during `Register`, opens the resources those services need during
`Boot`, and releases them during `Shutdown`. The [[App]] owns an ordered
registry of providers and drives that lifecycle exactly once per boot.

A provider has a narrow view of the app: it receives a
`provider.Application`, not `*hex.App`. The interface exposes `Bind`,
`Singleton`, `Make`, `On`, `Emit`, and `Environment` — enough to wire services,
subscribe to events, and choose environment-specific defaults, without leaking
the rest of the App.

## The contract

```go
type Service interface {
	Register(app Application) error
	Boot(ctx context.Context, app Application) error
}

type Shutdowner interface {
	Shutdown(ctx context.Context, app Application) error
}
```

`Service` is required. `Shutdowner` is optional: if a provider does not
implement it, the registry skips it. Embed `provider.Base` to get no-op
`Register` and `Boot` methods and implement only what you need — `Base` does not
implement `Shutdowner`, so add `Shutdown` when you own a resource.

## Lifecycle and ordering

```text
Register all providers   // registration order, every provider completes
Boot all providers       // same order
Shutdown booted providers // reverse order, Shutdowner only
```

All `Register` hooks run before the first `Boot` hook. Registration order is the
order passed to `App.Register`; a provider registered earlier boots earlier and
shuts down later. This is why the scaffolded `app/boot.go` puts config first and
log second:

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

`hex make provider` inserts new registrations above `// hex:providers`. Keep
that marker: it is the generator's insertion point, not decoration. The
first-class REPL adds one more provider, `provider.Repl()`, fixed after the
marker so its Boot phase sees every other provider's bindings; see [[REPL]].

If a `Register` hook fails, bootstrap stops at that provider and no `Boot` hook
runs. If a `Boot` hook fails, the registry shuts down the providers that already
booted, in reverse order, using a fresh five-second context, and returns the
boot error joined with any rollback error. A failure in `Shutdown` does not stop
the remaining providers; their errors are joined.

## What belongs in each phase

| Phase | Belongs there | Does not belong there |
|---|---|---|
| `Register` | `Bind`/`Singleton` calls; cheap configuration of factories. | I/O, opening connections, starting goroutines, blocking work. |
| `Boot` | Opening databases, running migrations, starting listeners, spawning workers; resolving dependencies with `Make`. | Replacing bindings that later providers may already have resolved. |
| `Shutdown` | Closing what `Boot` opened; stopping goroutines with the provided context. | Work that can fail because a dependency was never booted. |

The lifecycle is enforced by ordering, not by the type system. `Make` is
available during both phases (ADR-0001), because some providers need an early
primitive such as config during `Register`. The repository convention is still
to bind a lazy factory in `Register` and resolve in `Boot`: a binding registered
by a later provider is not visible yet during an earlier `Register`, but it is
visible to every `Boot`.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Service` | `interface { Register(Application) error; Boot(context.Context, Application) error }` | The required contract. |
| `Shutdowner` | `interface { Shutdown(context.Context, Application) error }` | Optional cleanup contract. |
| `Base` | `type Base struct{}` | Embeddable no-op `Service`. Not a `Shutdowner`. |
| `Application` | `interface { Bind, Singleton, Make, On, Emit, Environment }` | The app surface a provider sees. |
| `NewRegistry` | `func NewRegistry() *Registry` | Returns an empty registry. |
| `Add` | `func (r *Registry) Add(providers ...Service)` | Appends in order. |
| `Len` | `func (r *Registry) Len() int` | Number of registered providers. |
| `Register` | `func (r *Registry) Register(app Application) error` | Stops at the first error. |
| `Boot` | `func (r *Registry) Boot(ctx context.Context, app Application) error` | Rolls back already-booted providers on failure. |
| `Shutdown` | `func (r *Registry) Shutdown(ctx context.Context, app Application) error` | Reverse order, joined errors. |

In an app, use `App.Register`/`App.MustRegister`, which feed this same registry.
You rarely construct a `Registry` directly; it is exported for tests and for
code that embeds the lifecycle without an App.

## Example

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/provider"
)

type connection struct {
	dsn string
}

type Database struct {
	provider.Base

	conn *connection
}

func (p *Database) Register(app provider.Application) error {
	app.Singleton("db", func(*container.Container) (any, error) {
		return &connection{dsn: "sqlite://:memory:"}, nil
	})

	return nil
}

func (p *Database) Boot(_ context.Context, app provider.Application) error {
	value, err := app.Make("db")
	if err != nil {
		return err
	}

	p.conn = value.(*connection)

	return nil
}

func (p *Database) Shutdown(context.Context, provider.Application) error {
	fmt.Println("closing", p.conn.dsn)

	return nil
}

func main() {
	ctx := context.Background()

	kernel := hex.New()
	kernel.MustRegister(&Database{})

	if err := kernel.Bootstrap(ctx); err != nil {
		log.Fatal("bootstrap", "error", err)
	}

	defer func() {
		if err := kernel.Shutdown(ctx); err != nil {
			log.Error("shutdown", "error", err)
		}
	}()

	value, err := container.Make[*connection](kernel, "db")
	if err != nil {
		log.Fatal("resolve db", "error", err)
	}

	fmt.Println("db ready:", value.dsn)
}
```

```text
db ready: sqlite://:memory:
closing sqlite://:memory:
```

The `defer` runs before the process exits and after `main` finishes its work;
that is why the close line follows the ready line.

## Config-carrying providers

A provider that reads configuration usually ships embedded defaults and a CUE
schema through a `Configs() fs.FS` function, and the app's config provider adds
those sources. `hex/log/provider` is the small reference implementation: its
`Configs()` returns an `fs.FS` rooted at `log/provider/config`, holding
`log.toml` and `log.cue`, and its `Register` reads `log.*` values from the config
Store. That keeps framework defaults and
validation next to the provider that owns them.

## Model catalog contributions

`hex/model/provider` follows this lifecycle for the app's model catalog:
`modelprovider.Provider` reflects and validates its `Models` in `Register` and
binds `*model.Catalog` under `"models"`; a bad model fails Bootstrap. Plugin or
domain providers that own models but are not the app catalog provider use
`modelprovider.Contribute(defs...)` (or `ContributeTo(binding, defs...)`): its
`Boot` resolves the catalog and appends the definitions. Because every provider
has completed `Register` before any `Boot`, contributions can boot before or
after the catalog provider; they only need to boot before surface adapters that
build from the catalog. See [[Model]] for the model/catalog contract and
[[Model HTTP and OpenAPI]] for projection wiring.

## Failure modes

| Situation | Result |
|---|---|
| `Register` returns an error | `provider: register %T: …`; bootstrap stops before any `Boot`. |
| `Boot` returns an error | Booted providers roll back in reverse with a fresh five-second context; `provider: boot %T: …` is joined with rollback errors. |
| `Shutdown` returns an error | Remaining providers still get `Shutdown`; errors are joined. |
| A provider does not implement `Shutdowner` | It is skipped during shutdown; no error. |
| `App.Register` after `Bootstrap` | The App rejects it; providers cannot be added to a running App. |

A provider panic is not recovered by the registry. Treat `Register` and `Boot`
as startup code: return errors, do not panic, and reserve `log.Fatal` for `main`.

## Threading and ownership

- Lifecycle hooks run sequentially on the goroutine that called
  `App.Bootstrap`; the registry does not start parallel boot hooks.
- A provider owns every resource it opens. Bind a lazy factory rather than
  starting work in `Register`, and close the resource in `Shutdown`, using the
  context the registry passes.
- `Shutdown` receives the caller's context. During rollback after a failed boot,
  the registry substitutes a fresh context with a five-second deadline so a
  cancelled boot context cannot prevent cleanup.
- `App.Shutdown` clears the booted state but leaves providers in the registry.
  Do not use repeated `Bootstrap`/`Shutdown` calls as a restart mechanism; build
  a new [[App]] for a fresh lifecycle.

## References

- GoDoc: [`hex/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/provider)
- ADR-0001 (`docs/adr/0001-application-interface-exposes-make.md`) — the
  `Application` surface, including `Make` during both phases.
- ADR-0016 (`docs/adr/0016-runtime-environment-first-class.md`) — the
  `Environment()` method providers use for environment-aware defaults.
- Tests: `provider/registry_test.go`, `app_test.go`
- Related: [[App]], [[Container]], [[Install and scaffold your first project]],
  [[Model]]
