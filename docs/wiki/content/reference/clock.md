---
title: Clock
summary: "An injectable time source for testable code: the Clock interface, Real and Frozen implementations, and the swappable package-level default."
aliases: [clock, hex/clock, injectable clock, time source, frozen clock, test clock, testable time, real clock]
tags: [reference, utilities, time]
owner: "@jordanbrauer"
verified_until: 2027-06-08
infobox:
  package: "`hex/clock`"
  related: "[[Testing a hex app]], [[Cache]]"
---

# Clock

`hex/clock` provides an injectable time source for code that needs to be
testable without real sleeps or wall-clock drift. Hold a `clock.Clock` where you
would otherwise call `time.Now`, `time.Since`, or `time.Sleep` directly.
Production uses `Real`; tests use `Frozen`.

The package also exposes package-level `Now`, `Since`, and `Sleep` backed by a
swappable default, for code that cannot thread a `Clock` through its
constructors. Production defaults to `Real`; tests substitute a `Frozen` with
`SetDefault`.

## When to use it

- A component whose behaviour depends on elapsed time (TTL expiry, retry
  backoff, leases, rate windows) and whose tests must advance time
  deterministically.
- Code that needs the current time without calling `time.Now` directly, so a
  test can freeze it at a known instant.

Prefer passing a `Clock` explicitly into the component through a constructor or
provider binding. Use `SetDefault` only for legacy or package-level code paths
that have no injection point; it is process-global mutable state and parallel
tests that swap it can interfere with one another.

## API

`Clock` is the injectable time source:

```go
type Clock interface {
	Now() time.Time
	Since(t time.Time) time.Duration
	Sleep(d time.Duration)
}
```

| Symbol | Signature | Notes |
|---|---|---|
| `Clock` | `type Clock interface` | Implemented by `Real` and `*Frozen`. |
| `Real` | `type Real struct{}` | Stateless clock delegating to the standard `time` package. |
| `NewReal` | `func NewReal() Clock` | Returns a clock backed by `time.Now`, `time.Since`, and `time.Sleep`. |
| `Real.Now` | `func (Real) Now() time.Time` | Current wall time. |
| `Real.Since` | `func (Real) Since(t time.Time) time.Duration` | `time.Since(t)`. |
| `Real.Sleep` | `func (Real) Sleep(d time.Duration)` | `time.Sleep(d)`. |
| `Frozen` | `type Frozen struct` | Concurrency-safe clock whose time moves only through `Advance` or `Set`. |
| `NewFrozen` | `func NewFrozen(t time.Time) *Frozen` | Starts frozen at `t`. |
| `Frozen.Now` | `func (f *Frozen) Now() time.Time` | Returns the frozen instant. |
| `Frozen.Since` | `func (f *Frozen) Since(t time.Time) time.Duration` | `f.Now().Sub(t)`. |
| `Frozen.Sleep` | `func (f *Frozen) Sleep(time.Duration)` | No-op; call `Advance` in tests that expect time to pass. |
| `Frozen.Advance` | `func (f *Frozen) Advance(d time.Duration)` | Moves the frozen instant forward by `d`. |
| `Frozen.Set` | `func (f *Frozen) Set(t time.Time)` | Replaces the frozen instant, useful for scenario tests. |
| `Default` | `func Default() Clock` | Current package-level clock; nil if a nil clock was installed with `SetDefault(nil)` (package helpers then panic). |
| `SetDefault` | `func SetDefault(c Clock)` | Installs `c` as the package-level clock. |
| `Now` | `func Now() time.Time` | `Default().Now()`. |
| `Since` | `func Since(t time.Time) time.Duration` | `Default().Since(t)`. |
| `Sleep` | `func Sleep(d time.Duration)` | `Default().Sleep(d)`. |

`Frozen` uses a mutex around its instant, so `Now`, `Since`, `Advance`, and
`Set` are safe for concurrent use. `Frozen.Sleep` does not block or advance
time; a component that relies on `Sleep` to elapse time must be driven by
calling `Advance` from the test instead.

## Example

```go
package main

import (
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/clock"
)

func elapsed(c clock.Clock, since time.Time) time.Duration {
	return c.Since(since)
}

func main() {
	frozen := clock.NewFrozen(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	start := frozen.Now()
	frozen.Advance(90 * time.Minute)
	fmt.Println(elapsed(frozen, start))
}
```

```text
1h30m0s
```

To swap the package-level clock in a test, save and restore the previous one:

```go
prev := clock.Default()
clock.SetDefault(frozen)
t.Cleanup(func() { clock.SetDefault(prev) })
```

## Failure modes and gotchas

| Situation | Result |
|---|---|
| `Frozen.Sleep` called in a test expecting time to pass | Returns immediately without advancing `Now`; call `Advance` instead. |
| Package-level clock in parallel tests | `SetDefault` is process-global; parallel tests that swap it race on shared behaviour, so inject a `Clock` instead. |
| `SetDefault(nil)` then package-level call | `Default` returns nil; calling `Now`, `Since`, or `Sleep` panics. |
| `Default` before any `SetDefault` | Package init installs `Real`. |

## References

- GoDoc: [`hex/clock`](https://pkg.go.dev/github.com/jordanbrauer/hex/clock)
- Source: `clock/clock.go`
- Tests: `clock/clock_test.go`
- Related: [[Testing a hex app]], [[Cache]]
