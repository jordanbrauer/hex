---
title: Container
summary: "The named-binding IoC container: factories, transient versus singleton resolution, typed Make, the resolution-scoped container, and cycle errors."
aliases: [IoC container, DI container, dependency injection, bindings, singleton, factory, container scope]
tags: [reference, dependency-injection]
verified_until: 2027-06-08
infobox:
  package: "`hex/container`"
  related: "[[App]], [[Providers]]"
---

# Container

`container.Container` is hex's dependency-injection container. It maps a name to
a **Binding** — a factory that produces a value on demand. Resolution is by name
and, with the generic helpers, by type. The [[App]] owns one Container per
process; you can also use the package on its own.

A Binding is either:

- **transient** (`Bind`) — the factory runs on every `Make`, producing a fresh
  value;
- **singleton** (`Singleton`) — the factory runs at most once; its value, or its
  error, is cached for later resolutions.

## When to use it

- In a provider's `Register`, to publish the services that provider owns.
- In a provider's `Boot`, in app setup, or in a command, to resolve a service by
  name.
- In tests, to replace a binding before booting an [[App]].

Do not use the Container as a service locator inside domain code. Pass the
resolved dependency explicitly; resolve once at the edge (provider, command,
handler constructor), not on every business-logic call.

## The mental model

```go
type Factory func(*Container) (any, error)
```

A factory receives a `*Container`. Resolve the value's dependencies through
**that** container:

```go
c.Singleton("users", func(inner *container.Container) (any, error) {
	db, err := container.Make[*sql.DB](inner, "db")
	if err != nil {
		return nil, err
	}

	return NewUserService(db), nil
})
```

The container handed to a factory is **scoped to the current resolution**. It
shares bindings, the singleton cache, and the locks with its parent, but it
carries the path of names resolved to reach this point. That path is how cycles
are reported without inspecting goroutines.

The scoped container is not a child scope with isolated bindings, and it must
not be retained. A retained container keeps a stale path, so a later resolution
through it can report a cycle that is not on the current call stack. Resolving
through a different container — the root, an [[App]] — also starts a fresh path,
which defeats cycle detection; keep the chain intact by resolving through the
container the factory was given.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New() *Container` | Empty container. The zero value is not usable. |
| `Bind` | `func (c *Container) Bind(name string, fn Factory)` | Transient binding. Replaces an existing binding and clears its singleton cache. |
| `Singleton` | `func (c *Container) Singleton(name string, fn Factory)` | Caches the value and error after the first resolution; re-registering clears the cache. |
| `Make` | `func (c *Container) Make(name string) (any, error)` | Runs the factory. Reports a missing binding, a factory error, or a cycle. |
| `Make[T]` | `func Make[T any](c resolver, name string) (T, error)` | Resolves and type-asserts. Reports the produced type when the assertion fails. |
| `Must[T]` | `func Must[T any](c resolver, name string) T` | `Make[T]` that panics on error; for startup paths where a missing dependency is fatal. |
| `Has` | `func (c *Container) Has(name string) bool` | Reports whether a binding is registered. |
| `Count` | `func (c *Container) Count() int` | Number of bindings. |
| `List` | `func (c *Container) List() []string` | Binding names in alphabetical order. |
| `ErrCycle` | `var ErrCycle error` | Sentinel wrapped by every cycle error; test with `errors.Is`. |
| `CycleError` | `type CycleError struct { Path []string }` | The resolution path, ending with the name reached twice. |

`Make[T]` and `Must[T]` accept anything with `Make(string) (any, error)`, which
includes both `*container.Container` and `*hex.App`, so `container.Must[string](app, "greeting")`
resolves through an [[App]] directly.

## Example

```go
package main

import (
	"errors"
	"fmt"

	"github.com/jordanbrauer/hex/container"
)

type Store struct {
	DSN string
}

func main() {
	c := container.New()

	c.Singleton("store", func(*container.Container) (any, error) {
		return &Store{DSN: "sqlite://app.db"}, nil
	})

	store, err := container.Make[*Store](c, "store")
	if err != nil {
		panic(err)
	}

	fmt.Println(store.DSN)

	c.Bind("a", func(inner *container.Container) (any, error) {
		return inner.Make("b")
	})
	c.Bind("b", func(inner *container.Container) (any, error) {
		return inner.Make("a")
	})

	_, err = c.Make("a")

	var cycle *container.CycleError
	if errors.As(err, &cycle) {
		fmt.Println("cycle:", cycle.Path)
	}

	fmt.Println("is ErrCycle:", errors.Is(err, container.ErrCycle))
}
```

```text
sqlite://app.db
cycle: [a b a]
is ErrCycle: true
```

## Failure modes

| Situation | Result |
|---|---|
| Binding is missing | `container: binding "name" not found` |
| Factory returns an error | The error is returned unchanged; `errors.Is`/`errors.As` still work. |
| `Make[T]` sees a different type | `container: binding "name" is <got>, not <want>` |
| A resolution path repeats a name | `*CycleError` wrapping `ErrCycle`, with the path in `Path`. |
| `Must[T]` hits any of the above | Panics with the underlying error. |
| A factory is needed concurrently | Transient factories may run in parallel; singleton factories run once, guarded by `sync.Once`. |

Singleton errors are cached too: a failed first resolution is returned on every
later `Make` until the binding is registered again. Rebind with `Bind` or
`Singleton` to discard the cached instance or error.

## Threading and ownership

- A Container is safe for concurrent use. Its bindings and singleton entries are
  guarded by a read/write mutex; singleton construction is guarded by
  `sync.Once`.
- Cycle paths are per-resolution. Sibling resolutions derived from one parent do
  not share path storage, so a diamond-shaped dependency graph does not produce
  false cycles under concurrency.
- The Container creates values but does not close them. A provider that opens a
  database, listener, or file owns its shutdown; see [[Providers]].
- Replacing a binding does not close the value it previously produced. Rebind
  during setup, before consumers resolve it.

## References

- GoDoc: [`hex/container`](https://pkg.go.dev/github.com/jordanbrauer/hex/container)
- ADR-0001 (`docs/adr/0001-application-interface-exposes-make.md`) — the
  provider-facing interface that exposes `Make` during Register and Boot.
- Tests: `container/container_test.go`, `container/cycle_test.go`,
  `container/bench_test.go`
- Related: [[App]], [[Providers]], [[What hex is]]
