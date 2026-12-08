---
title: App
summary: "The process-wide App: what it owns, how New/Register/Bootstrap/Shutdown drive provider lifecycle, and the surface providers see."
aliases: [app kernel, application, hex.App, bootstrap]
tags: [reference, runtime]
verified_until: 2027-06-08
infobox:
  package: "`hex`"
  related: "[[Container]], [[Providers]], [[Environments]]"
---

# App

`hex.App` is the process-wide App. It owns the [[Container]], the
provider registry, the event bus, and the detected [[Environments|environment]].
Create one with `hex.New`, register [[Providers]], call `Bootstrap` once, do the
work, and call `Shutdown` before the process exits.

There is one App per process. Domain code should not receive it: bind the
services it needs in the Container and resolve those instead. Providers never
receive the concrete `*hex.App` either — they get the narrower
`provider.Application` interface, so they can bind, resolve, publish events, and
read the environment without owning the App.

## When to use it

- In `main`, to assemble the provider list and drive startup and shutdown.
- In tests, through `hextest.NewApp` when you need a booted App without
  repeating the lifecycle.
- In an app's `app/boot.go`, as the value passed to `kernel.Register` and then
  `app.Bootstrap`.

Do not construct an App in a library, provider, or handler. Do not pass `*App`
through domain APIs — that hides dependencies the Container already names.

## Lifecycle

```text
hex.New()
  └─ Register(providers...)        // append to the registry, in order
       └─ Bootstrap(ctx)
            ├─ every provider Register   // registration order
            └─ every provider Boot       // same order
                 └─ work
                      └─ Shutdown(ctx)   // reverse boot order
```

`Bootstrap` runs two phases. It calls `Register` on every provider first, then
calls `Boot` on every provider in the same order. That means a provider's `Boot`
can resolve any binding registered by any provider, including one registered
after it. Every `Register` call completes before the first `Boot` call.

`Bootstrap` is idempotent after it completes: a second call returns `nil`
without re-running hooks. It does not serialize concurrent callers, though —
two goroutines entering `Bootstrap` before the completed flag is set can both
run the lifecycle. Call it once from `main`.

If a provider's `Boot` fails, the registry shuts down the providers that did boot
in reverse order, using a fresh five-second context, and returns the boot error
joined with any rollback error. See [[Providers]].

`Shutdown` visits every booted provider that implements `provider.Shutdowner`
in reverse boot order. It returns a joined error if one or more providers fail,
but it always visits every provider. Before `Bootstrap` completes, `Shutdown` is a
no-op.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(opts ...Option) *App` | Empty container, event bus, and registry; detects the environment when no option sets it. |
| `WithContainer` | `func WithContainer(c *container.Container) Option` | Replaces the default container, usually to pre-seed a test. |
| `WithEventBus` | `func WithEventBus(b *events.Bus) Option` | Replaces the default event bus. |
| `WithEnvironment` | `func WithEnvironment(e env.Environment) Option` | Overrides detection. |
| `Register` | `func (a *App) Register(providers ...provider.Service) error` | Appends in order. Fails after `Bootstrap`. |
| `MustRegister` | `func (a *App) MustRegister(providers ...provider.Service)` | Panics on `Register` failure; for `main` and setup code. |
| `Bootstrap` | `func (a *App) Bootstrap(ctx context.Context) error` | Runs all `Register` hooks, then all `Boot` hooks. Idempotent after success. |
| `Shutdown` | `func (a *App) Shutdown(ctx context.Context) error` | Reverse-order cleanup; no-op before bootstrap. |
| `BootedAt` | `func (a *App) BootedAt() time.Time` | Completion time, or the zero time before bootstrap. |
| `Container` | `func (a *App) Container() *container.Container` | Escape hatch for `List`, `Count`, `Has`. |
| `Environment` | `func (a *App) Environment() env.Environment` | The resolved runtime environment. |
| `Events` | `func (a *App) Events() *events.Bus` | Escape hatch for `EmitAsync`, `Size`, and other bus methods. |
| `Bind`, `Singleton` | `func (a *App) Bind(name string, fn container.Factory)` | Delegates to the Container. |
| `Make` | `func (a *App) Make(name string) (any, error)` | Untyped resolution. Prefer `container.Make[T](app, name)`. |
| `On`, `Emit` | `func (a *App) On(event string, fn events.Subscriber) func()` | Delegates to the event bus. `On` returns an unsubscribe function. |

`*App` satisfies `provider.Application` (`Bind`, `Singleton`, `Make`, `On`,
`Emit`, `Environment`). The compile-time assertion lives in `app.go`, so a
provider-interface change breaks the build at the App.

## Example

```go
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/provider"
)

type greeter struct {
	provider.Base
}

func (p *greeter) Register(app provider.Application) error {
	app.Singleton("greeting", func(*container.Container) (any, error) {
		return "hello from hex", nil
	})

	return nil
}

func main() {
	ctx := context.Background()

	log.Init(log.WithLevel(log.InfoLevel))

	kernel := hex.New(hex.WithEnvironment(env.Production))

	if err := kernel.Register(&greeter{}); err != nil {
		log.Fatal("register providers", "error", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		log.Fatal("bootstrap", "error", err)
	}

	defer func() {
		if err := kernel.Shutdown(ctx); err != nil {
			log.Error("shutdown", "error", err)
		}
	}()

	greeting, err := container.Make[string](kernel, "greeting")
	if err != nil {
		log.Fatal("resolve greeting", "error", err)
	}

	fmt.Println(greeting)
	fmt.Println("booted at", kernel.BootedAt().Format(time.RFC3339))
	fmt.Println("environment", kernel.Environment())
}
```

```text
hello from hex
booted at 2026-12-07T20:20:42-05:00
environment production
```

The timestamp follows the local zone of the machine that ran it. The scaffolded
app packages this sequence as `app.Bootstrap` and calls it from `main`; see
[[Install and scaffold your first project]] for the generated `app/boot.go` and
its `// hex:providers` marker.

## Failure modes

| Situation | Result |
|---|---|
| `Register` after `Bootstrap` | `hex: cannot Register providers after Bootstrap`; the provider list is unchanged. |
| A provider's `Register` returns an error | Bootstrap stops at that provider; no `Boot` hook runs. |
| A provider's `Boot` returns an error | Booted providers are shut down in reverse with a fresh five-second context; the original error and any rollback errors are joined. |
| A provider's `Shutdown` returns an error | Remaining providers still shut down; the errors are joined. |
| `Make` on an unregistered name | `container: binding "name" not found`. |
| `Make` returns the wrong concrete type | `container.Make[T]` reports the produced and requested types. |

`Register` failure wraps nothing, while provider lifecycle errors are wrapped by
the registry (`provider: register %T: …`, `provider: boot %T: …`) so the failing
provider type is in the message.

## Threading and ownership

- The Container and event bus are safe for concurrent use. The App's `booted`
  flag and `BootedAt` are guarded by a mutex.
- Bootstrap and Shutdown are lifecycle calls, not per-request calls. Invoke them
  once from `main`; do not bootstrap from request handlers or goroutines.
- The App owns the Container, event bus, and registry. It does not own values a
  provider binds — a provider that opens a resource is responsible for closing
  it in `Shutdown`.

## References

- GoDoc: [`hex`](https://pkg.go.dev/github.com/jordanbrauer/hex)
- ADR-0001 (`docs/adr/0001-application-interface-exposes-make.md`) — why
  `provider.Application` exposes `Make` during both lifecycle phases.
- ADR-0016 (`docs/adr/0016-runtime-environment-first-class.md`) — why the
  environment lives on the App and is detected at `New`.
- Tests: `app_test.go`, `provider/registry_test.go`
- Related: [[Container]], [[Providers]], [[Environments]], [[Logging]],
  [[What hex is]]
