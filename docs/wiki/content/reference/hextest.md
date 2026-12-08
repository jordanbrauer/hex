---
title: App in tests
summary: "hextest.NewApp boots a real hex.App for a test: environment pinned to Test, providers registered, Bootstrap run, and Shutdown scheduled through t.Cleanup."
aliases: [hextest, hex/hextest, test app, test bootstrap, app in tests, boot an app in a test]
tags: [reference, testing]
verified_until: 2027-06-08
infobox:
  package: "`hex/hextest`"
  related: "[[App]], [[Providers]], [[Web testing]], [[Environments]]"
---

# App in tests

`hex/hextest` is one function: `NewApp`. It builds a real [[App]] for a test —
environment pinned to Test, every provider you pass registered, `Bootstrap` run,
and `Shutdown` scheduled through `t.Cleanup`. The point is to exercise the app's
actual wiring ([[Container]] bindings, config, providers, routes) instead of a
hand-assembled stand-in, while still getting a clean process boundary per test.

It is a thin lifecycle helper, not a test framework. There are no assertions, no
fixtures, and no fake providers: a test that needs a fake binds one itself.

## When to use it

- An acceptance or integration test needs the real provider stack — the
  [[Web testing|webtest client]], a migrated database, a configured cache.
- A provider's `Register`/`Boot` interaction is under test.
- A test needs `config`/`container.Make` to behave exactly as in `main`.

Do not boot an App to unit-test a function that takes its dependencies as
parameters; construct the value directly. Do not use it to test the CLI binary;
a compiled `hex` is exercised through its command tree, not through an App.

## What it does

`hextest.NewApp(t, providers...)` performs the same four steps a `main` does,
with the test as owner:

```text
hex.New(hex.WithEnvironment(env.Test))
  ├── Register(providers...)              queues providers, no I/O
  ├── Bootstrap(context.Background())     provider Register, then Boot
  └── t.Cleanup(Shutdown)                 reverse provider order, after the test
```

- `Register` only appends to the registry; the provider's own `Register` runs
  inside `Bootstrap`, in the order given. Provider order matters exactly as it
  does in production — config first, then providers that read it.
- A failure in register or bootstrap calls `t.Fatalf` with a `hextest: …`
  message, so the test stops where the wiring failed.
- `Shutdown` runs in `t.Cleanup` with a fresh `context.Background()`; an error
  there is reported with `t.Errorf` and does not stop the test's cleanup chain.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `NewApp` | `func NewApp(t *testing.T, providers ...provider.Service) *hex.App` | Boots the App; returns it for `Container()`, `Make`, `Events()`, and the rest of `hex.App`. |

There is no option bag. The signature pins three decisions on purpose:

| Decision | Value | Why |
|---|---|---|
| Environment | `env.Test` | Config's env overlay (`.env.test`) and any `IsTest` branch see the test environment. |
| Context | `context.Background()` | No per-test deadline on boot or shutdown. Use a manual assembly when a test needs a timeout. |
| Owner | `*testing.T` | `t.Fatalf`, `t.Helper`, and `t.Cleanup` are the lifecycle. |

`NewApp` takes `*testing.T`, not `testing.TB`. It cannot be used from a
benchmark or from a helper declared against `testing.TB`, and it must be called
on the test goroutine — `t.Fatalf` from another goroutine is a test bug.

## Supplying the provider list

`NewApp` accepts the same `[]provider.Service` the app's `Boot` function
registers. Two patterns keep that list in one place.

**A `Providers()` helper beside `Boot`.** The scaffold's `app/boot.go` lists
providers inline; extracting them lets `main` and tests share one list. `hex
init` does not generate this helper, so add it when the test needs it:

```go
// app/boot.go
package app

import (
	"github.com/jordanbrauer/hex"
	hexprovider "github.com/jordanbrauer/hex/provider"

	"example.com/yourapp/app/provider"
)

// Providers returns the providers Boot registers, so tests can boot the same
// wiring without duplicating the list.
func Providers() []hexprovider.Service {
	return []hexprovider.Service{
		provider.Config(),
		provider.Database(),
		provider.Web(),
	}
}

func Boot(kernel *hex.App) error {
	return kernel.Register(Providers()...)
}
```

The alias is forced: the app's provider subpackage and `hex/provider` are both
named `provider`. The app's own constructors keep the plain `provider` name;
only the framework's `Service` type needs the alias.

```go
kernel := hextest.NewApp(t, app.Providers()...)
```

**Manual assembly** when the test needs a custom context, a different
environment, or a boot order the helper cannot express. `examples/swapi/main_test.go`
uses the same Boot → Bootstrap → `t.Cleanup(Shutdown)` shape; the snippet below
pins Test explicitly, while swapi leaves the environment to `env.Detect`:

```go
kernel := hex.New(hex.WithEnvironment(env.Test))

if err := app.Boot(kernel); err != nil {
	t.Fatalf("boot: %v", err)
}

ctx := context.Background()

if err := kernel.Bootstrap(ctx); err != nil {
	t.Fatalf("bootstrap: %v", err)
}

t.Cleanup(func() { _ = kernel.Shutdown(ctx) })
```

Do not mix the two: `NewApp` already bootstraps, so calling `Bootstrap` on its
result is a no-op, and registering providers after `Bootstrap` returns
`hex: cannot Register providers after Bootstrap`.

## Example

```go
package app_test

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/provider"
)

// spy records which lifecycle hooks ran.
type spy struct {
	provider.Base
	registered bool
	shutdown   bool
	seenEnv    env.Environment
}

func (p *spy) Register(app provider.Application) error {
	p.registered = true
	p.seenEnv = app.Environment()

	return nil
}

func (p *spy) Shutdown(context.Context, provider.Application) error {
	p.shutdown = true

	return nil
}

func TestBoot(t *testing.T) {
	s := &spy{}

	t.Run("booted", func(t *testing.T) {
		kernel := hextest.NewApp(t, s)

		if !s.registered {
			t.Fatal("provider did not register")
		}

		if s.seenEnv != env.Test {
			t.Fatalf("provider saw %v, want Test", s.seenEnv)
		}

		if kernel.Environment() != env.Test {
			t.Fatalf("app environment = %v, want Test", kernel.Environment())
		}
	})

	// The subtest ending ran NewApp's t.Cleanup, which shut the App down.
	if !s.shutdown {
		t.Fatal("provider did not shut down")
	}
}
```

## Isolation and cleanup

- **A fresh App and Container** per call. Bindings, event subscribers, and
  provider state do not leak between tests that each call `NewApp`.
- **Cleanup is LIFO.** `t.Cleanup` runs in reverse registration order, so
  anything you registered before `NewApp` is torn down *after* the App shut down;
  anything registered after it runs *before*. Do not assume the App outlives a
  handle created after it.
- **The config default is process-wide.** The config provider installs its
  `*Store` as a package-level default (`config.SetDefault`), and the last App to
  boot wins. Providers resolve the store from their own Container, but code that
  calls the package-level `config.Get` helpers reads whichever App booted most
  recently. Keep App-booting tests sequential, or avoid the package helpers in
  parallel tests.
- **The environment is Test, not "a test config".** Config's per-environment
  file is the `.env.<environment>` overlay (`.env.test`), which wins over the
  base `.env`. Per-namespace TOML is not environment-selected: a test that needs
  different TOML layers a separate `Sources` entry or a `UserDir` in its config
  provider.
- **The web provider starts its listener.** `hex/web/provider`'s `Boot` calls
  `Server.Start`, so booting the full provider list opens the configured
  address. `webtest` does not use that listener (it wraps `Echo()` in an
  `httptest` server), so point the test configuration at `:0` when the address
  is yours to choose, or run such tests serially.
- **Shutdown is best-effort.** `NewApp` reports a shutdown error with
  `t.Errorf`; a test that must prove a clean shutdown should call
  `kernel.Shutdown` itself and assert the error.

## Failure modes

| Situation | Result |
|---|---|
| A provider's `Register` fails | `t.Fatalf("hextest: register: …")`; no App is returned. |
| A provider's `Boot` fails | `t.Fatalf("hextest: bootstrap: …")`; no App-level `Shutdown` is scheduled. The provider registry rolls back the providers that did boot, so only the failing provider's own pre-error work is left behind. |
| `Shutdown` fails | `t.Errorf("hextest: shutdown: …")` during cleanup. |
| Two providers bind the same name | The later binding replaces the earlier one, as in production; the earlier provider is silently shadowed. |
| `NewApp` is called after a previous App booted | A second App exists; both see their own Container, but the package-level config default now points at the new one. |
| A test calls `t.Parallel()` around `NewApp` | The Apps boot concurrently and compete for process-wide defaults (last boot wins). Prefer serial boot, or isolate the globals explicitly. |

## Threading and ownership

- The returned `*hex.App` is owned by the test: `NewApp` shuts it down, the test
  may use it until the test returns. Do not hand it to a goroutine that outlives
  the test.
- `NewApp` is not goroutine-safe to call concurrently from one `*testing.T`
  (the `*testing.T` methods it uses are not). Call it once per test, on the test
  goroutine.
- Providers that start goroutines own them; `Shutdown` is where they stop. A
  provider that forgets to stop one leaves it running for the rest of the test
  binary. Audit new providers in their `Shutdown`.
- The App's `context.Background()` means boot never times out. A slow provider
  makes a slow test with no deadline; use manual assembly with a timeout when
  that matters.

## References

- GoDoc: [`hex/hextest`](https://pkg.go.dev/github.com/jordanbrauer/hex/hextest),
  [`hex`](https://pkg.go.dev/github.com/jordanbrauer/hex)
- Tests: `hextest/hextest_test.go`, `examples/swapi/main_test.go`,
  `cmd/hex/app/command/make/harness_test.go`
- Related: [[App]], [[Providers]], [[Container]], [[Environments]],
  [[Configuration]], [[Web testing]], [[Testing a hex app]]
