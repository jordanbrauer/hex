---
title: Pool
summary: "The alitto/pond v2 wrapper: New and NewResult, bounded concurrency, queue size and non-blocking submission, task groups, cancellation, metrics, and graceful shutdown."
aliases: [pool, hex/pool, worker pool, task pool, workerpool, goroutine pool, concurrency, pond, bounded concurrency, task group]
tags: [reference, concurrency]
verified_until: 2027-06-08
infobox:
  package: "`hex/pool`"
  related: "`github.com/alitto/pond/v2`, [[Queue]], [[Scheduled jobs]], [[Providers]]"
---

# Pool

`hex/pool` is a thin wrapper around
[alitto/pond v2](https://github.com/alitto/pond) for bounded in-process
concurrency. A `Pool` runs at most *N* tasks at once, queues the rest, and gives
you join handles, cancellation, and counters.

The wrapper's job is naming and lifecycle, not behaviour: every type is an alias
to pond's, so the full upstream API is available through the alias, and hex adds
a few helpers (`Shutdown`, `Snapshot`, `Metrics`, `BasePool`) plus hex-consistent
option names. See ADR-0010 (`docs/adr/0010-pool-wraps-pond.md`) for why the
framework wraps rather than rolls its own.

## When to use it

- To fan out *N* independent units of work with a concurrency ceiling: `N` rows
  to fetch, `N` files to hash, `N` upstream calls to make.
- Inside an HTTP handler, a queue consumer, or a cron job, where the surrounding
  trigger is sequential but the work inside it is not.
- In tests that need to assert ordering, bounding, or panic isolation of
  concurrent work.

Do not use it for delivery or durability — that is a [[Queue]]. Do not use it for
timing — that is [[Scheduled jobs|hex/cron]]. A pool holds nothing after the
process exits and has no retry policy.

## The mental model

```text
pool.New(maxConcurrency, opts...)      maxConcurrency = simultaneous tasks
  │                                    queue = waiting tasks (opt-in bound)
  ├── Submit(func())       -> Task       fire and forget, but joinable
  ├── SubmitErr(func() error) -> Task    same, with an error
  ├── TrySubmit(...)       -> (Task, bool)   non-blocking when full
  ├── NewGroup()           -> TaskGroup      batch join
  └── Snapshot(pool)       -> Metrics        counters, point in time

pool.Shutdown(ctx, p)
  └── StopAndWait in a goroutine; ctx bounds the wait
```

Concurrency, backlog, and dropping are three separate knobs:

| Knob | Default | Effect |
|---|---|---|
| `maxConcurrency` (`New`'s first argument) | required | Tasks running at once. `0` means unlimited, i.e. a goroutine per task. |
| `WithQueueSize(n)` | pond's `Unbounded` | Tasks allowed to wait when every worker is busy. Submission blocks when the queue is full. `0` disables the internal queue, so a blocking submit waits for a worker to free up and a non-blocking submit drops the task; it does not raise the concurrency ceiling. |
| `WithNonBlocking(true)` | `false` | With a queue size, submission **drops** instead of blocking when full. |

`maxConcurrency: 0` is a footgun with a friendly name: it removes the bound you
came to the pool for. Pick a real ceiling.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(maxConcurrency int, opts ...Option) Pool` | `Pool` is `pond.Pool`. |
| `NewResult` | `func NewResult[R any](maxConcurrency int, opts ...Option) ResultPool[R]` | A pool whose tasks return `R`. |
| `WithQueueSize` | `func WithQueueSize(n int) Option` | Caps the backlog. |
| `WithNonBlocking` | `func WithNonBlocking(v bool) Option` | Drop instead of block when the backlog is full. |
| `WithContext` | `func WithContext(ctx context.Context) Option` | The pool's context; cancel it to stop the pool. |
| `Shutdown` | `func Shutdown(ctx context.Context, p BasePool) error` | Graceful drain, bounded by `ctx`. |
| `Snapshot` | `func Snapshot(p BasePool) Metrics` | Reads every counter at once. |
| `Metrics` | `type Metrics struct` | Timestamp plus the counters and limits below. |
| `BasePool` | `type BasePool interface` | The minimum every pond pool satisfies, used by `Shutdown` and `Snapshot`. |

Aliased types — the escape hatch to pond's full surface:

| Alias | Upstream type | Notable methods |
|---|---|---|
| `Pool` | `pond.Pool` | `Submit`, `SubmitErr`, `TrySubmit`, `Go`, `NewGroup`, `NewGroupContext`, `NewSubpool`, `Resize`, `Context`, `Stop`, `StopAndWait`, counters. |
| `ResultPool[R]` | `pond.ResultPool[R]` | Typed `Submit`, `SubmitErr`, `TrySubmit`, `NewGroup`. |
| `Task` | `pond.Task` | `Done() <-chan struct{}`, `Wait() error`. |
| `ResultTask[R]` | `pond.Result[R]` (upstream also defines a non-deprecated `pond.ResultTask[R]` with the same methods) | `Done()`, `Wait() (R, error)`. |
| `TaskGroup` | `pond.TaskGroup` | `Submit`, `SubmitErr`, `Wait`, `Done`, `Stop`, `Context`. |
| `Option` | `pond.Option` | Pass upstream options hex does not re-export. |

Because `Option` is pond's, an option hex does not wrap is still reachable — for
example `pond.WithoutPanicRecovery()` can be mixed with `pool.WithQueueSize(n)` in
one call. Reach for the upstream option when hex has no name for it, and prefer
the hex name when it does, so the codebase reads consistently.

`Metrics` fields: `Timestamp`, `MaxConcurrency`, `QueueSize`, `RunningWorkers`,
`SubmittedTasks`, `WaitingTasks`, `SuccessfulTasks`, `FailedTasks`,
`CompletedTasks`, `DroppedTasks`, `CanceledTasks`, `Stopped`.

## Task groups and cancellation

A `TaskGroup` is the join handle for a batch. `Wait` returns the first error
among the tasks (or the context's error), after every task finishes or is
cancelled.

| Method | Behaviour |
|---|---|
| `Submit(func())` / `SubmitErr(func() error)` | Queue a task into the group. |
| `Wait() error` | Wait for all tasks; first error wins. |
| `Done() <-chan struct{}` | Closed when all tasks finish, one errors, or the group stops. |
| `Stop()` | Cancel the remaining tasks. Running tasks are **not** interrupted. |
| `Context() context.Context` | Cancelled when the parent context is cancelled or any task errors. |

Cancellation is cooperative, and it is the task's job to cooperate: the pool
cannot interrupt a running function. Pass `group.Context()` (or your own
context) into the work so a `Stop` or a failed sibling can short-circuit it:

```go
func fanOut(ctx context.Context, p pool.Pool, ids []int, work func(context.Context, int) error) error {
	group := p.NewGroupContext(ctx)
	groupCtx := group.Context()

	for _, id := range ids {
		group.SubmitErr(func() error {
			return work(groupCtx, id)
		})
	}

	return group.Wait()
}
```

The tasks receive `group.Context()`, so when one of them returns an error the
rest see a cancelled context on their next check — provided `work` looks at it.

`WithContext` works one level up: it sets the pool's context, so once it is
cancelled the pool reports `Stopped() == true`, tasks that have not started yet
resolve with pond's `ErrContextCanceled`, and a blocking submit that is waiting
for queue space returns the context error. Tasks already running are not interrupted.

Panics are caught. pond recovers a panicking task and turns it into an error, so
`SubmitErr(...).Wait()` returns an error wrapping pond's `ErrPanic` and the pool
keeps working. Do not disable that unless you mean to crash the process.

## Shutdown

`Shutdown` is hex's own helper, and its contract is narrower than pond's:

| Call | Behaviour |
|---|---|
| `p.Stop()` | Stop accepting tasks; returns a task for the remaining ones. |
| `p.StopAndWait()` | Stop and block until in-flight tasks finish. No timeout. |
| `pool.Shutdown(ctx, p)` | `StopAndWait` in a goroutine, bounded by `ctx`. `nil` on a clean drain, `ctx.Err()` if the deadline hits first. |

On a deadline, `Shutdown` returns while the drain goroutine keeps waiting in the
background — the tasks are not killed. Give it a deadline you can live with and
treat a returned `context.DeadlineExceeded` as "work overran its budget", not as
"pool broken".

## Example

Ten tasks on a four-worker pool, a typed pool for a result, a snapshot of the
counters, and the two shutdowns:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/jordanbrauer/hex/pool"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	p := pool.New(4, pool.WithQueueSize(16))

	var handled atomic.Int64

	// A task group is the join handle for a batch of submissions.
	group := p.NewGroup()

	for i := 0; i < 10; i++ {
		group.Submit(func() {
			time.Sleep(10 * time.Millisecond)
			handled.Add(1)
		})
	}

	if err := group.Wait(); err != nil {
		log.Fatal("group: ", err)
	}

	// A typed pool collects results and errors.
	results := pool.NewResult[string](2)

	task := results.SubmitErr(func() (string, error) {
		return "ok", nil
	})

	value, err := task.Wait()
	if err != nil {
		log.Fatal("task: ", err)
	}

	metrics := pool.Snapshot(p)
	fmt.Printf("handled=%d completed=%d max_concurrency=%d\n",
		handled.Load(), metrics.CompletedTasks, metrics.MaxConcurrency)
	fmt.Println("typed task:", value)

	if err := pool.Shutdown(ctx, results); err != nil {
		log.Fatal("shutdown results: ", err)
	}

	if err := pool.Shutdown(ctx, p); err != nil {
		log.Fatal("shutdown: ", err)
	}

	fmt.Println("stopped:", p.Stopped())
}
```

```text
handled=10 completed=10 max_concurrency=4
typed task: ok
stopped: true
```

Go 1.22 and later give each loop iteration its own variable, so the closure may
capture `i` directly; pass it as a parameter when the code also has to compile on
an older toolchain.

## Failure modes

| Situation | Result |
|---|---|
| `Submit` on a stopped pool | The returned task resolves to pond's `ErrPoolStopped`. |
| `TrySubmit` when no slot is available (all workers busy, queue full or disabled) | `(task, false)`; `TrySubmit` never blocks, so the task is dropped and `DroppedTasks` grows. |
| `Submit` when the queue is full and blocking | The call **blocks** until space appears or the pool context is cancelled. |
| A task panics | Recovered; `Wait` returns an error wrapping pond's `ErrPanic`. |
| A group task errors | `Wait` returns that error; the group's context is cancelled. |
| `Shutdown` deadline passes | `ctx.Err()`; the drain continues in the background. |
| `maxConcurrency` is `0` | Unlimited goroutines; `MaxConcurrency()` reports the huge sentinel value. |

## Threading and ownership

- A pool is safe for concurrent use from any goroutine.
- The pool owns its worker goroutines; tasks own their captured state. There is
  no shared work queue you can inspect or reorder beyond the counters.
- Pools are constructed by the application, not by a provider — there is no
  `hex/pool/provider`, and no config namespace. Build the pool where its
  concurrency ceiling is known, bind it if several components need it, and shut
  it down in the same place.
- Shut a pool down before the process exits, or in-flight work is abandoned
  mid-flight when the runtime ends.

## Relationship to queue and cron

The three units of work are easy to confuse, and the distinction is the point:

| Package | Trigger | Durability | Retry | Unit |
|---|---|---|---|---|
| [[Queue]] / [[Queue jobs]] | a publish | backend-dependent | yes, with backoff and dead letters | message / job |
| [[Scheduled jobs]] (`hex/cron`) | a cron expression | none — the scheduler is in-process | no | cron job |
| `hex/pool` | a `Submit` call | none | no | task |

A queue consumer that wants to handle several messages at once, a cron job that
fans out over rows, and an HTTP handler that parallelises upstream calls all use
a pool for the concurrency and keep their trigger where it is. ADR-0010 records
why hex did not build a per-subscription concurrency knob into the queue instead:
the access pattern had not surfaced yet.

## References

- GoDoc: [`hex/pool`](https://pkg.go.dev/github.com/jordanbrauer/hex/pool)
- Upstream: [alitto/pond v2](https://github.com/alitto/pond)
- ADR-0010 (`docs/adr/0010-pool-wraps-pond.md`) — wrap pond rather than roll our
  own, and why the queue does not use it yet.
- Tests: `pool/pool_test.go`
- Related: [[Queue]], [[Queue jobs]], [[Scheduled jobs]], [[App]]
