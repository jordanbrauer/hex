---
title: Events
summary: "The in-process event Bus: On, Emit and EmitAsync, subscriber ordering and error reporting, concurrency and lifecycle, App wiring, and the emit-only Lua module."
aliases: [events, event bus, hex/events, bus, pub/sub, subscriber, emitter, emit, event]
tags: [reference, events]
verified_until: 2027-06-08
infobox:
  package: "`hex/events`"
  lua: "`events` module (`hex/events/lua`)"
  related: "[[App]], [[Providers]], [[Queue]], [[Lua bindings]]"
---

# Events

`hex/events` is the framework's in-process publish/subscribe bus. A `Bus` maps
event names to a list of `Subscriber` functions and dispatches a payload to
them. Every `*hex.App` owns one unconditionally, so providers can publish and
subscribe without any setup (ADR-0003,
`docs/adr/0003-events-as-core-primitive.md`).

The bus is deliberately small: registration, synchronous dispatch, a
fire-and-forget asynchronous dispatch, and a subscription count. It is not a
[[Queue]] — there is no persistence, delivery guarantee, retry, or
cross-process transport. When a side effect must survive a crash or reach
another service, use a queue, not an event.

## When to use it

- A domain action should trigger independent follow-ups inside the same process
  — send a welcome mail after `user.registered`, write an audit row after
  `order.paid`.
- A [[Providers|provider]] wants to react to another subsystem without the two
  importing each other.
- A test wants to assert that a code path published an event, with no broker to
  start.
- A Lua script should announce something to Go subscribers through
  `events.emit` (the module is installed by `hex/lua/provider`).

Do not use it for work that must happen exactly once, for jobs that need
retries or a dead-letter path ([[Queue jobs]]), or as a general concurrency
primitive. `EmitAsync` starts a goroutine; it does not create a durable task.

## The mental model

```text
events.New()                     (hex.New() creates one for the App)
  ├── On(name, fn)        -> unsubscribe func
  │       subscribers[name] = [fn, ...]        registration order
  ├── Emit(name, data...) -> error
  │       snapshot(name) → fn(data...) for each, sequentially
  └── EmitAsync(name, data...)
          snapshot(name) → goroutine → fn(data...) for each
                                      errors go to hex/log only

events.Bus has no Close or Shutdown: subscriptions die with the process.
```

The dispatch rules are the whole contract:

| Call | What happens |
|---|---|
| `On` | Appends one subscription and returns a function that removes that exact subscription. Registering the same function twice runs it twice. The unsubscribe function is safe to call repeatedly. |
| `Emit` | Runs every subscriber for the name in registration order, on the caller's goroutine. Returns the **first** non-nil subscriber error. Every remaining subscriber still runs. An event with no subscribers returns `nil`. |
| `EmitAsync` | Returns immediately, then runs the subscribers in registration order on a new goroutine. If there are no subscribers, it returns without starting one. Subscriber errors are logged through `hex/log` and never returned to the caller. |
| `Size` | Total subscriptions across every event name. Useful in tests and diagnostics; it is not a per-event count. |

`Emit` snapshots the subscription list before dispatching. Subscribing or
unsubscribing from inside a handler therefore affects the *next* emission, not
the one already running: a handler removed mid-dispatch still receives that
emission, and a handler added mid-dispatch waits for the next one. The bus holds
no lock while a subscriber runs, so a subscriber may emit another event.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Subscriber` | `type Subscriber func(...any) error` | Receives the variadic payload. A non-nil return reports failure. |
| `New` | `func New() *Bus` | Returns an empty bus. The zero value is not usable. |
| `On` | `func (b *Bus) On(event string, fn Subscriber) func()` | Registers and returns an idempotent unsubscribe function. |
| `Emit` | `func (b *Bus) Emit(event string, data ...any) error` | Synchronous; first error wins. |
| `EmitAsync` | `func (b *Bus) EmitAsync(event string, data ...any)` | Fire and forget; errors are logged, not returned. |
| `Size` | `func (b *Bus) Size() int` | Subscriptions across all events. |

Inside a hex app, prefer the [[App]] surface: `app.On` and `app.Emit` delegate
to the bus, and `app.Events()` returns the bus itself for `EmitAsync` and
`Size`. `hex.New(hex.WithEventBus(b))` replaces the default bus, which is how a
test can share or observe one.

## Synchronous dispatch and errors

Errors are synchronous control flow and are never delivered through the event
bus. A failed subscriber returns an error from `Emit` so the caller can handle
it; structured failure notifications such as `operation.failed` are optional
observability events, not an error transport. Durable or retryable background
work belongs to [[Queue]] and [[Queue jobs]]. See [[Errors]] and
[[Handle and report errors]] for the error model, boundary reporter, and the
events/actors separation.

```go
if err := kernel.Emit("user.registered", "alice"); err != nil {
	log.Error("event failed", "event", "user.registered", "error", err)
}
```

`Emit` stops collecting errors after the first one but does not stop
dispatching, so a failing mailer does not prevent the audit subscriber from
running. The returned error is the first failure in registration order, which
is why subscription order matters when several handlers can fail. If you need
every error, collect them inside a single subscriber or emit from a component
that aggregates them; the bus does not expose a multi-error result.

## Asynchronous dispatch and error reporting

```go
kernel.Events().EmitAsync("order.paid", "ord-2", "eur")
```

`EmitAsync` is for side effects whose failure the emitter cannot act on. Each
subscriber error is logged at Error level with the message
`events: async subscriber returned error` and the attributes `event` and
`error`, through `hex/log` (that is, `slog.Default`). Nothing is retried and
nothing is buffered.

That logging path has two sharp edges:

- **A quiet logger hides the failure.** `log.Init()` without a level installs
  hex's default `FatalLevel` handler, which drops Error records. The scaffolded
  app registers `hex/log/provider`, whose default `log.level` is `info`, so
  async errors are visible there. If you use `hex/events` without that provider,
  configure a level that admits errors.
- **Shutdown does not wait.** The goroutine is untracked; `app.Shutdown` does
  not join it. A process that exits immediately after `EmitAsync` can lose the
  work. If the side effect must finish, call it synchronously or hand it to a
  queue or [[Pool]].

## Threading and lifecycle

The bus is safe for concurrent use: `On`, unsubscribe, `Size`, and the
snapshot read are mutex-guarded, and `Emit`/`EmitAsync` operate on a copy of
the subscriber slice. The subscribers themselves are not serialised across
emissions: two `Emit` calls, or an `Emit` racing an `EmitAsync`, can run the
same subscriber concurrently. A subscriber that touches shared state needs its
own synchronisation.

| Situation | Result |
|---|---|
| Zero-value `Bus` | `On` panics assigning into a nil map. Call `New` (or `hex.New`). |
| No subscribers | `Emit` returns `nil`; `EmitAsync` returns without starting a goroutine. |
| Subscriber panics | Not recovered. An `Emit` panics on the caller's goroutine; an `EmitAsync` panic crashes the process from its background goroutine. |
| Unsubscribe during dispatch | The running dispatch still calls the removed handler; later emissions do not. |
| Unsubscribe twice | No-op. |
| Bus replaced with `WithEventBus` | The App and all providers use the replacement; subscriptions on the old bus are not carried over. |
| App shutdown | Subscriptions are not closed and async dispatches are not awaited. |

Payloads are not copied. Every subscriber receives the same values the emitter
passed, and an `EmitAsync` payload is shared with the background goroutine. If
the payload is a mutable map or slice, treat it as read-only or copy it before
emitting.

## Testing emitted events

`hextest.NewEventRecorder(t, bus, names...)` subscribes to named events on the
real bus and records their payload args without replacing existing subscribers:

```go
rec := hextest.NewEventRecorder(t, app.Events(), "order.paid")

if err := service.Paid(ctx, "ord-1"); err != nil {
	t.Fatalf("Paid: %v", err)
}

paid := rec.AssertEmitted("order.paid")
rec.AssertEmittedCount("order.paid", 1)
rec.AssertNotEmitted("order.refunded")
```

The recorder watches only the names passed to `NewEventRecorder` (the bus has no
wildcard), copies the argument slice per emission, is safe for concurrent use,
and unsubscribes in `t.Cleanup`. `Records(name)`, `All()`, and `Count(name)`
return captured data without failing the test. See [[App in tests]] for the full
helper reference.

## The Lua module

When a shared `*hex/lua.Environment` is bound, `hex/lua/provider` installs the
`events` module:

```lua
local events = require("events")

local ok, err = events.emit("user.created", { id = 1, name = "alice" })
if err ~= nil then
  error(err)
end
```

`events.emit(name, payload?)` returns the module-wide `(value, err)` tuple
(ADR-0026): `true` and `nil` on success, `nil` and a message on failure. The
payload is converted with `hex/lua/conv`, so a Lua table arrives at a Go
subscriber as `map[string]any` or `[]any`. An omitted payload arrives as a
single `nil` argument, keeping the subscriber's vararg count aligned with the
call shape. Dispatch is synchronous: a failing Go subscriber becomes the call's
error.

The module is emit-only. Lua cannot subscribe to events; cross-goroutine
callbacks into an `LState` would need serialisation, and the current scripting
surface does not require it. See [[Lua bindings]] for the module descriptor and
stub model.

## Example

```go
package main

import (
	"errors"
	"fmt"

	"github.com/jordanbrauer/hex"
)

func main() {
	kernel := hex.New()

	unsubscribe := kernel.On("order.paid", func(data ...any) error {
		fmt.Printf("audit: order=%v currency=%v\n", data[0], data[1])
		return nil
	})

	kernel.On("order.paid", func(...any) error {
		return errors.New("mailer unavailable")
	})

	kernel.On("order.paid", func(data ...any) error {
		fmt.Printf("analytics: order=%v\n", data[0])
		return nil
	})

	if err := kernel.Emit("order.paid", "ord-1", "eur"); err != nil {
		fmt.Println("emit returned:", err)
	}

	fmt.Println("subscribers:", kernel.Events().Size())

	unsubscribe()
	unsubscribe() // safe to call twice

	fmt.Println("subscribers after unsubscribe:", kernel.Events().Size())
}
```

```text
audit: order=ord-1 currency=eur
analytics: order=ord-1
emit returned: mailer unavailable
subscribers: 3
subscribers after unsubscribe: 2
```

The failing mailer does not stop the analytics subscriber, and the first
failing subscriber's error is the one `Emit` returns. Outside an App, `events.New()`
returns the same bus with no App around it.

## References

- GoDoc: [`hex/events`](https://pkg.go.dev/github.com/jordanbrauer/hex/events)
- ADR-0003 (`docs/adr/0003-events-as-core-primitive.md`) — why every App has a
  bus, and why `On`/`Emit` are part of `provider.Application`.
- Tests: `events/bus_test.go`, `events/lua/lua_test.go`,
  `hextest/events_test.go`
- Related: [[App]], [[Providers]], [[Queue]], [[Queue jobs]], [[Lua bindings]],
  [[Logging]], [[Events and queues]]
