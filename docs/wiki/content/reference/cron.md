---
title: Scheduled jobs
summary: "The robfig/cron v3 wrapper: the Scheduler interface, cron expressions with optional seconds, registration and removal, Start/Stop lifecycle, error and panic handling, and timezone."
aliases: [cron, hex/cron, scheduler, schedule, scheduled jobs, cron job, cron expression, recurring jobs, periodic jobs, tick]
tags: [reference, scheduling]
verified_until: 2027-06-08
infobox:
  package: "`hex/cron`"
  provider: "`hex/cron/provider`"
  related: "`github.com/robfig/cron/v3`, [[Providers]], [[Pool]], [[Logging]]"
---

# Scheduled jobs

`hex/cron` schedules recurring work with cron expressions. A `Cron` owns a
[robfig/cron v3](https://github.com/robfig/cron) scheduler, registers named jobs,
starts the ticker, and stops it with a bounded wait for in-flight work.

"Job" is overloaded in hex on purpose: a cron **Job** is a scheduled trigger with
a name and a cron expression, while a queue **Job** carries a payload and retry
policy ([[Queue jobs]]). They share the word and nothing else — a cron job that
needs durability and retries dispatches a queue job from inside its run function.

## When to use it

- Recurring maintenance in a long-lived process: a nightly cleanup, a five-minute
  sync, an hourly report.
- Through `hex/cron/provider` in a hex app, so the scheduler starts during Boot
  and stops during Shutdown.
- With `cron.New()` directly in a test, where you can register an every-second
  job and observe it without waiting a minute.

Do not use it as a distributed scheduler. Every process that boots the provider
runs its own copy of every job; a job that must run once per cluster needs a lock
(a database row, a queue with dedup) or must run outside the app. Do not use it
for one-shot delays — `queue.PublishOptions.Delay` and the jobs layer's `Delay`
already do that.

## The mental model

```text
cron.New(opts...)                  robfig scheduler + hex/log adapter + root ctx
  ├── Schedule(name, spec, job)    validate, parse, register by name
  ├── Remove(name) bool            unregister by name
  ├── Names() []string             sorted, safe while running
  ├── Start()                      start the ticker; idempotent
  └── Stop(ctx)                    cancel the root ctx, then wait for running jobs

each tick:
  jobRunner.Run()
    ├── recover a panic → hexlog.Error with the stack
    ├── call job(ctx) with the scheduler's root context
    └── an error → hexlog.Error("cron: job failed", "job", name, ...)
```

Two properties follow from that shape:

- **A job error never stops the scheduler.** Failures and panics are logged per
  run; the next tick happens anyway. Alert on the log line, not on the process.
- **The job's context is the scheduler's, not a per-run one.** `Stop` cancels it,
  so a job that polls `ctx.Done()` can wind down instead of being abandoned.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Cron` | `type Cron struct` | The hex-owned scheduler. |
| `New` | `func New(opts ...Option) *Cron` | Builds the scheduler; does not start it. |
| `WithSeconds` | `func WithSeconds() Option` | Enables six-field expressions (seconds precision). |
| `Schedule` | `func (c *Cron) Schedule(name, spec string, job Job) error` | Registers by name. Errors on an empty name, a nil job, a duplicate name, or an invalid spec. |
| `Remove` | `func (c *Cron) Remove(name string) bool` | `true` when a job was removed. |
| `Names` | `func (c *Cron) Names() []string` | Sorted; safe while the scheduler runs. |
| `Start` | `func (c *Cron) Start()` | Starts the ticker. Repeated calls are no-ops. |
| `Stop` | `func (c *Cron) Stop(ctx context.Context) error` | Cancels the root context, waits for in-flight jobs or `ctx`. |
| `Job` | `func(context.Context) error` | The unit of work. |
| `Scheduler` | `type Scheduler interface` | `Schedule`, `Remove`, `Names` — the minimum consumers need, so a test fake need not import robfig. |

`Option` is `func(*Cron)`, and hex exports exactly one: `WithSeconds`. Everything
else about the parser — including the timezone — is the wrapper's default.

## Expressions

| Form | Fields | Enabled by |
|---|---|---|
| Standard | `minute hour day-of-month month day-of-week` | default |
| With seconds | `second minute hour day-of-month month day-of-week` | `cron.WithSeconds()` |
| Descriptors | `@yearly`, `@monthly`, `@weekly`, `@daily`, `@hourly`, `@every 5m` | both forms |

```text
┌───────────── minute (0–59)
│ ┌─────────── hour (0–23)
│ │ ┌───────── day of month (1–31)
│ │ │ ┌─────── month (1–12)
│ │ │ │ ┌───── day of week (0–6, Sunday = 0)
│ │ │ │ │
* * * * *
```

A six-field expression moves everything right by one and prepends seconds. The
classic mistake is registering a five-field spec on a scheduler built with
`WithSeconds` (or the reverse): the parse fails and `Schedule` returns the
robfig error, so the mistake surfaces at registration, not at 3am.

## Timezone

The scheduler runs in `time.Local`, which is robfig's default and the only
behaviour hex exposes — there is no location option, because `WithSeconds` is the
one `Option` the package ships and `Cron` has no exported field to set. Two
practical consequences:

- "midnight" means midnight in the server's zone. A container with `TZ` unset is
  usually UTC; pin `TZ` explicitly if the schedule depends on a wall-clock hour.
- For a schedule that must follow a business zone regardless of the host, either
  set `TZ` for the process or convert inside the job and run it at a safe
  interval.

Daylight-saving transitions can skip or repeat an hour, as they do for any cron
implementation. A job that must not double-run across a repeated hour needs
idempotency of its own.

## Lifecycle

```text
New → Schedule (n times) → Start ──────────────→ Stop
                                │                  │
                                │                  ├── cancel the root context
                                └── ticks          └── wait for in-flight jobs
```

`Start` is safe to call more than once: only the first call launches the ticker.
`Stop` is not reversible — it cancels the scheduler's root context, so a
restarted `Cron` would hand its jobs a cancelled context. Construct a new `Cron`
instead. After `Stop`, `Names` still reports what was registered, and `Remove`
still works.

Jobs registered before `Start` fire on their first matching tick. Jobs registered
while the scheduler runs are picked up on the next matching tick; `Remove` and
`Schedule` take the scheduler's mutex, so registering from another goroutine is
safe.

`Stop` blocks until every running job returns or the context expires — give it a
deadline in seconds. A job that ignores its context can hold shutdown open until
that deadline.

## Provider

`hex/cron/provider` wires a scheduler into the app lifecycle.

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"scheduler"` | Container name for the `*cron.Cron`. |
| `Options` | `nil` | Passed to `cron.New`, e.g. `[]cron.Option{cron.WithSeconds()}`. |

The provider has no shutdown-timeout field: `Shutdown` passes the app's shutdown
context straight to `Stop`, so the deadline you give `hex.App.Shutdown` is the
deadline the scheduler honours.

| Phase | Action |
|---|---|
| `Register` | Constructs the `Cron` and binds it. No goroutines, no I/O. |
| `Boot` | Calls `Start()`. |
| `Shutdown` | Calls `Stop(ctx)` with the app's shutdown context. |

Register jobs from another provider that resolves `"scheduler"` during its own
`Boot`:

```go
type reportProvider struct {
	provider.Base
}

func (p *reportProvider) Boot(ctx context.Context, app provider.Application) error {
	sched, err := container.Make[*cron.Cron](app, "scheduler")
	if err != nil {
		return err
	}

	return sched.Schedule("nightly-report", "0 3 * * *", func(context.Context) error {
		fmt.Println("building report")

		return nil
	})
}
```

Provider order does not matter for that resolution: every `Register` hook runs
before the first `Boot` hook (see [[Providers]]), so the binding exists even when
the jobs provider is listed first. Registering during `Boot` rather than
`Register` is the better habit regardless — `Schedule` needs a valid expression
and a non-nil function, and an error-returning `Boot` can report both.

There is no config namespace for cron: expressions belong in code, where they are
reviewable and greppable.

## Example

An every-second job (which needs `WithSeconds`), run for one tick and stopped:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jordanbrauer/hex/cron"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Without WithSeconds, specs are the standard five-field form.
	sched := cron.New(cron.WithSeconds())

	ran := make(chan struct{}, 1)

	if err := sched.Schedule("tick", "* * * * * *", func(ctx context.Context) error {
		select {
		case ran <- struct{}{}:
		default:
		}

		return nil
	}); err != nil {
		log.Fatal("schedule: ", err)
	}

	fmt.Println("registered:", sched.Names())

	sched.Start()

	select {
	case <-ran:
		fmt.Println("tick ran")
	case <-time.After(3 * time.Second):
		log.Fatal("job did not run within 3s")
	}

	fmt.Println("removed:", sched.Remove("tick"))

	if err := sched.Stop(ctx); err != nil {
		log.Fatal("stop: ", err)
	}
}
```

```text
registered: [tick]
tick ran
removed: true
```

Ticks are wall-clock aligned, so an every-second job can fire almost immediately
after `Start` — the example relies on that to finish in about a second.

## Failure modes

| Situation | Result |
|---|---|
| Empty name | `cron: name is required` |
| Nil job | `cron: job is required` |
| Duplicate name | `cron: job "x" already registered` |
| Invalid expression | `cron: schedule "x": …` (robfig's parse error) |
| Unknown name to `Remove` | `false`, no change |
| Job returns an error | Logged at Error through [[Logging|hex/log]]; scheduler continues |
| Job panics | Recovered and logged with a stack, including the job name; next tick runs |
| `Stop` deadline passes | `ctx.Err()`; the wait ends, the cancellation already happened |

## Threading and ownership

- `Cron` guards its name map and the scheduler's entry list with a mutex;
  `Schedule`, `Remove`, and `Names` are safe while the ticker runs.
- Each tick starts the job in its own goroutine (robfig's), so jobs can run
  concurrently with each other. A job that needs bounded concurrency inside
  itself should use a [[Pool]].
- The `Cron` owns its goroutines; `Stop` is what releases them.
- The provider owns the `Cron` it builds; an app that constructs its own should
  stop it before exiting.
- Logs flow through hex/log: robfig's routine messages at Debug, failures and
  panics at Error. Raise the log level to see ticks.

## References

- GoDoc: [`hex/cron`](https://pkg.go.dev/github.com/jordanbrauer/hex/cron),
  [`hex/cron/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/cron/provider)
- Upstream: [robfig/cron v3](https://github.com/robfig/cron)
- ADR-0010 (`docs/adr/0010-pool-wraps-pond.md`) — the naming and lifecycle
  convention hex wrappers follow, with cron as the cited precedent.
- Tests: `cron/cron_test.go`
- Related: [[Providers]], [[Pool]], [[Logging]], [[Queue jobs]]
