---
title: Events and queues
summary: "Define events and subscribers, choose Emit or EmitAsync, publish and consume through a real queue, add retries, backoff and dead letters with the jobs runner, wire it into the app lifecycle, and test it deterministically."
aliases: [events and queues, async work guide, events guide, queue guide, jobs guide, background jobs guide, event subscribers guide]
tags: [guides, events, queue]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Events and queues

This guide works the async path of a hex app. It starts with an in-process
event and its subscribers, shows what `Emit` and `EmitAsync` do with a
failing handler, publishes and consumes messages through the memory and SQLite
queues, puts named jobs with retries, exponential backoff and dead-letter
routing on top, wires the runner into the app lifecycle, and ends with tests
that witness success, retry and failure without sleeping.

The three layers answer different questions:

```text
events.Bus          "Something happened in this process."   sync, no retry, no durability
  On / Emit / EmitAsync

queue.Queue         "Deliver these bytes to a consumer."    async, at-least-once
  Publish / Subscribe          memory | sqlite backends

queue/jobs.Runner   "Run this named job, retry it, keep it." queue + payload + policy
  Register / Dispatch / Start / Stop
```

Use the bus for follow-ups the request cannot act on (audit, analytics,
cache invalidation) and a queue or the job runner for work that must outlive
the request, cross a process boundary, or be retried later. The exact API is
in [[Events]], [[Queue]], and [[Queue jobs]]; the layering decision is ADR-0009
(`docs/adr/0009-queue-layered-model.md`).

Every program below ran against the current tree, and its output is the output
those runs printed. Timestamps in log lines and durations in test output vary
between runs; everything else is stable.

## Before you start

- Go 1.26 or newer.
- A module that can import `github.com/jordanbrauer/hex`. In a project created
  by [[Install and scaffold your first project]] that is already true.

The examples run in a scratch module. Point its `replace` at your hex checkout,
because a checkout's pseudo-version is not on the module proxy:

```bash
mkdir asyncdemo && cd asyncdemo
go mod init example.com/asyncdemo
go mod edit -require=github.com/jordanbrauer/hex@v0.0.0
go mod edit -replace github.com/jordanbrauer/hex=/path/to/hex
```

Use an absolute path if the checkout is not a sibling directory. In a
scaffolded app, skip this block and use the module it wrote.

Each program below is a complete `main.go` in its own directory. Create the
directory, paste the file in, then run `go mod tidy` before `go run ./<dir>`.
Re-run tidy after pasting a program that adds an import: it fetches the
modules that program needs, which is also how the SQLite example gets its
driver.

## Define an event and its subscribers

An event is a name plus a variadic payload. A subscriber is a
`func(...any) error` registered with `On`. Every hex App owns a bus:

```go
// events/main.go
package main

import (
	"errors"
	"fmt"

	"github.com/jordanbrauer/hex"
)

func main() {
	kernel := hex.New()

	unsubscribe := kernel.On("order.paid", func(data ...any) error {
		fmt.Printf("audit: recorded order %v\n", data[0])

		return nil
	})

	kernel.On("order.paid", func(...any) error {
		return errors.New("mailer unavailable")
	})

	kernel.On("order.paid", func(data ...any) error {
		fmt.Printf("analytics: counted order %v\n", data[0])

		return nil
	})

	err := kernel.Emit("order.paid", "ord-1")
	if err != nil {
		fmt.Println("Emit returned:", err)
	}

	fmt.Println("subscriptions:", kernel.Events().Size())

	unsubscribe()
	unsubscribe() // idempotent

	fmt.Println("subscriptions after unsubscribe:", kernel.Events().Size())
}
```

```bash
go run ./events
```

```text
audit: recorded order ord-1
analytics: counted order ord-1
Emit returned: mailer unavailable
subscriptions: 3
subscriptions after unsubscribe: 2
```

Read the output as the bus contract:

- **Registration order is dispatch order.** Audit ran before analytics.
- **One failing subscriber does not stop the others.** The mailer returned an
  error and analytics still ran.
- **`Emit` returns the first non-nil error.** The mailer's error came back;
  there is no multi-error result, so collect several failures inside one
  subscriber if you need all of them.
- **`On` returns an unsubscribe function.** Calling it twice is safe, and
  `Events().Size()` counts subscriptions across every event name.

`Emit` snapshots the subscriber list before dispatching, so unsubscribing from
inside a handler affects the next emission, not the one already running. The
bus holds no lock while a handler runs, so a subscriber may emit another event.

The bus has no `Close`. Subscriptions die with the process, and `app.Shutdown`
neither closes them nor waits for an `EmitAsync` goroutine. Payloads are passed
by reference, not copied: treat a map or slice payload as read-only, or copy it
before emitting.

To react to another subsystem without importing it, register from the
provider's `Register`, where `provider.Application` exposes `On` and `Emit`.
Inside a provider whose `recordPayment` method handles the work:

```go
func (p *payments) Register(app provider.Application) error {
	app.On("order.paid", func(data ...any) error {
		return p.recordPayment(data[0].(string))
	})

	return nil
}
```

`hex.New(hex.WithEventBus(bus))` replaces the default bus, which is how a test
shares one bus across two Apps. The bus is safe for concurrent use, but it does
not serialise emissions: two concurrent `Emit` calls can run the same
subscriber at once, so a subscriber that touches shared state needs its own
lock.

## Choose Emit or EmitAsync

Both dispatch to the same subscribers. They differ in who sees an error and
who waits:

| | `Emit` | `EmitAsync` |
|---|---|---|
| Runs on | the caller's goroutine | a new goroutine per emission |
| Returns | the first subscriber error | nothing |
| Waits for subscribers | yes | no |
| Error visibility | the return value | `hex/log` at Error level |
| App shutdown waits | not applicable | no |
| Retries | none | none |

`EmitAsync` is for side effects whose failure the emitter cannot act on. Each
subscriber error is logged at Error level with the message
`events: async subscriber returned error` and the attributes `event` and
`error`:

```go
// async/main.go
package main

import (
	"fmt"
	"time"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/log"
)

func main() {
	log.Init(log.WithLevel(log.InfoLevel))

	kernel := hex.New()

	kernel.On("user.registered", func(data ...any) error {
		return fmt.Errorf("welcome mailer: %v is unavailable", data[0])
	})

	kernel.Events().EmitAsync("user.registered", "ada")

	// EmitAsync returns before the handler runs; give the goroutine a
	// moment so the log line is not cut off by process exit.
	time.Sleep(50 * time.Millisecond)

	fmt.Println("main: EmitAsync returned with no error value")
}
```

```bash
go run ./async
```

```text
ERRO events: async subscriber returned error event=user.registered error="welcome mailer: ada is unavailable"
main: EmitAsync returned with no error value
```

`log.Init(log.WithLevel(log.InfoLevel))` is load-bearing. `log.Init()` with no
level installs hex's `FatalLevel` handler, which drops Error records, so the
same program with a bare `log.Init()` prints only the `main:` line. The
scaffold's log provider defaults to `info`, which is why an app logs these
failures without extra setup. See [[Logging]] for the level knobs.

> [!WARNING]
> An `EmitAsync` goroutine is untracked: `app.Shutdown` does not join it, and a
> panic inside it crashes the process. A process that exits right after
> `EmitAsync` can lose the work silently. When the side effect must finish, call
> it synchronously, or hand it to a queue or the [[Pool]].

## Publish and consume through a queue

`hex/queue` is the async transport: publish bytes to a topic, subscribe a
handler to that topic, and let the backend own retries. The memory backend is
the fastest way to see the contract, and it is the backend tests use.

```go
// queue/main.go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jordanbrauer/hex/queue"
	"github.com/jordanbrauer/hex/queue/memory"
)

func main() {
	ctx := context.Background()

	q := memory.New(memory.Options{
		MaxRetries: 3,
		RetryDelay: 50 * time.Millisecond,
	})

	defer func() { _ = q.Close(ctx) }()

	// Publishing before a subscriber exists is fine: the message waits on
	// the topic until a consumer arrives.
	id, err := q.Publish(ctx, "emails", []byte(`{"to":"ada@example.com"}`))
	if err != nil {
		log.Fatal("publish: ", err)
	}

	fmt.Println("published:", id)

	delivered := make(chan string, 1)

	sub, err := q.Subscribe(ctx, "emails", func(_ context.Context, msg *queue.Message) error {
		delivered <- fmt.Sprintf("%s (attempt %d)", msg.Body, msg.Attempts)

		return nil
	})
	if err != nil {
		log.Fatal("subscribe: ", err)
	}

	defer func() { _ = sub.Close(ctx) }()

	fmt.Println("delivered:", <-delivered)

	// A delayed publish becomes visible after at least the delay; the
	// memory backend polls for due messages every 50ms by default.
	start := time.Now()

	if _, err := q.Publish(ctx, "emails",
		[]byte(`{"to":"grace@example.com"}`),
		queue.PublishOptions{Delay: 100 * time.Millisecond},
	); err != nil {
		log.Fatal("publish: ", err)
	}

	fmt.Println("delivered:", <-delivered)
	fmt.Println("delay observed:", time.Since(start) >= 100*time.Millisecond)

	// A handler that returns an error asks the backend to redeliver the
	// message; Attempts is 1 on the first delivery and grows from there.
	retried := make(chan string, 1)

	retrySub, err := q.Subscribe(ctx, "reports", func(_ context.Context, msg *queue.Message) error {
		if msg.Attempts < 2 {
			return fmt.Errorf("transient failure on attempt %d", msg.Attempts)
		}

		retried <- fmt.Sprintf("%s (attempt %d)", msg.Body, msg.Attempts)

		return nil
	})
	if err != nil {
		log.Fatal("subscribe: ", err)
	}

	defer func() { _ = retrySub.Close(ctx) }()

	if _, err := q.Publish(ctx, "reports", []byte("monthly.csv")); err != nil {
		log.Fatal("publish: ", err)
	}

	fmt.Println("redelivered:", <-retried)
}
```

```bash
go run ./queue
```

```text
published: m1
delivered: {"to":"ada@example.com"} (attempt 1)
delivered: {"to":"grace@example.com"} (attempt 1)
delay observed: true
redelivered: monthly.csv (attempt 2)
```

What the program demonstrates, in delivery terms:

- **A message can wait for its consumer.** The first publish happened before
  any subscription; it was delivered when one arrived.
- **`nil` acknowledges, an error asks for redelivery.** The `reports` handler
  failed on attempt 1 and the backend handed the same message back with
  `Attempts: 2`.
- **`MaxRetries` caps total attempts, not extra retries.** With
  `MaxRetries: 3`, a message gets attempts 1, 2 and 3 and is then dropped.
  Zero means retry forever.
- **Dropping is silent.** The memory backend has no dead-letter topic, which
  is exactly what the job layer adds.
- **The delay is polled.** `PublishOptions.Delay` is resolution-bound by
  `PollInterval` (50ms for memory), not scheduled on a per-message timer.
- **Message IDs are backend-specific.** `m1` is the memory backend's sequence
  number; do not parse it.
- **`DedupKey` is ignored by the memory backend.** Its publish method has no
  duplicate window.

The memory backend also recovers handler panics as errors, round-robins ready
messages across competing subscribers, and keeps per-topic FIFO order for
messages that are ready at the same time. `Close` stops consumers and drops
anything still pending, so it is not a drain point for durable work.

## Switch to durable delivery with SQLite

The memory backend loses everything on exit. `hex/queue/sqlite` keeps messages
in a `queue_messages` table, deletes them when a handler acknowledges, and
makes an abandoned message visible again after a visibility timeout. The shape
of the API is the same; the program adds the driver and the schema init:

```go
// sqlite/main.go
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/queue"
	"github.com/jordanbrauer/hex/queue/sqlite"
)

func main() {
	ctx := context.Background()

	dir, err := os.MkdirTemp("", "hex-queue-*")
	if err != nil {
		log.Fatal(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	dsn := "file:" + filepath.Join(dir, "queue.db") +
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"

	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatal("open: ", err)
	}

	defer func() { _ = conn.Close() }()

	if err := sqlite.Init(ctx, conn); err != nil {
		log.Fatal("init: ", err)
	}

	first := sqlite.New(conn, sqlite.Options{PollInterval: 25 * time.Millisecond})

	if _, err := first.Publish(ctx, "reports", []byte("monthly.csv")); err != nil {
		log.Fatal("publish: ", err)
	}

	// Stop the producer side; the message stays in the database.
	if err := first.Close(ctx); err != nil {
		log.Fatal("close: ", err)
	}

	second := sqlite.New(conn, sqlite.Options{PollInterval: 25 * time.Millisecond})
	defer func() { _ = second.Close(ctx) }()

	got := make(chan string, 1)

	if _, err := second.Subscribe(ctx, "reports", func(_ context.Context, msg *queue.Message) error {
		got <- string(msg.Body)

		return nil
	}); err != nil {
		log.Fatal("subscribe: ", err)
	}

	select {
	case body := <-got:
		fmt.Println("redelivered after restart:", body)
	case <-time.After(2 * time.Second):
		log.Fatal("no delivery within 2s")
	}
}
```

```bash
go run ./sqlite
```

```text
redelivered after restart: monthly.csv
```

The second queue instance is a stand-in for a restarted process: it finds the
row the first instance published. The blank import of `modernc.org/sqlite` is
the driver, and `go mod tidy` fetches it along with hex's dependencies. Two
SQLite rules matter here:

- **The database is the application's.** `sqlite.Init` creates the schema
  idempotently; an app that already runs migrations can fold the embedded
  `schema.sql` into its migration set instead.
- **`:memory:` is per connection.** If the pool hands `Init` one connection
  and a subscriber another, the subscriber sees no schema. Use a file, or pin
  `MaxOpenConns: 1` with `:memory:`. File-backed databases need WAL and a busy
  timeout in the DSN, as above, or concurrent writers meet `SQLITE_BUSY`.

`DedupKey` is enforced here by a unique index on `(topic, dedup_key)`. Unlike
memory, a duplicate publish returns the existing message ID.

In an app, `hex/queue/provider` binds one queue and closes it during shutdown.
Its `Backend` hook selects the driver in code, because a driver import and a
schema init cannot come from configuration alone:

`sqliteQueue` lives in `hex/queue/provider` (imported as `queueprovider` when it
collides with `hex/provider`) and needs `database/sql`, `hex/queue` and
`hex/queue/sqlite` in scope:

```go
func sqliteQueue(conn *sql.DB) *queueprovider.Provider {
	return &queueprovider.Provider{
		Backend: func() queue.Queue {
			return sqlite.New(conn, sqlite.Options{VisibilityTimeout: 30 * time.Second})
		},
	}
}
```

[[Queue]] covers the driver options, the claim/delete protocol, and the
provider fields.

## Put a job layer on the queue

Raw messages are bytes. `hex/queue/jobs` adds a named job, a JSON payload, and
the policy a real background task needs: attempts, exponential backoff, and a
dead-letter topic. The envelope is plain JSON, so an inspector can decode it
without importing the package:

```json
{"name":"send-receipt","payload":{"order_id":"ord-1"},"attempt":0,"dispatched_at":"2026-12-08T12:00:00Z"}
```

```go
// jobs/main.go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jordanbrauer/hex/queue"
	"github.com/jordanbrauer/hex/queue/jobs"
	"github.com/jordanbrauer/hex/queue/memory"
)

type welcome struct {
	Email string `json:"email"`
}

// deadLetter is the payload the runner publishes to the dead-letter topic:
// a job envelope plus the failing message's ID and error.
type deadLetter struct {
	jobs.Envelope
	OriginalID string `json:"original_id"`
	Error      string `json:"error"`
}

func main() {
	ctx := context.Background()

	q := memory.New(memory.Options{})
	defer func() { _ = q.Close(ctx) }()

	runner := jobs.NewRunner(q, jobs.Options{
		Topic:           "app.jobs",
		DeadLetterTopic: "app.jobs.dead",
		MaxAttempts:     3,
		BaseBackoff:     50 * time.Millisecond,
		MaxBackoff:      time.Second,
	})

	delivered := make(chan string, 1)
	dead := make(chan deadLetter, 2)
	attempts := 0

	runner.Register("send-welcome", func(_ context.Context, payload json.RawMessage) error {
		var w welcome
		if err := json.Unmarshal(payload, &w); err != nil {
			return err
		}

		attempts++
		if attempts < 2 {
			return errors.New("smtp unavailable")
		}

		delivered <- w.Email

		return nil
	})

	deadSub, err := q.Subscribe(ctx, "app.jobs.dead", func(_ context.Context, msg *queue.Message) error {
		var dl deadLetter
		if err := json.Unmarshal(msg.Body, &dl); err != nil {
			return err
		}

		dead <- dl

		return nil
	})
	if err != nil {
		log.Fatal("subscribe dead-letter topic: ", err)
	}

	defer func() { _ = deadSub.Close(ctx) }()

	// Register every handler before Start; a job that arrives before its
	// handler is registered would be dead-lettered as unknown.
	runner.Register("charge-card", func(context.Context, json.RawMessage) error {
		return errors.New("card declined")
	})

	if err := runner.Start(ctx); err != nil {
		log.Fatal("start: ", err)
	}

	defer func() { _ = runner.Stop(ctx) }()

	// The first attempt fails, so the runner republishes after 50ms.
	if _, err := runner.Dispatch(ctx, "send-welcome", welcome{Email: "ada@example.com"}); err != nil {
		log.Fatal("dispatch: ", err)
	}

	fmt.Printf("delivered to %s after %d attempt(s)\n", <-delivered, attempts)

	// An unknown name cannot succeed on retry, so it is dead-lettered on
	// the first delivery.
	if _, err := runner.Dispatch(ctx, "no-such-job", nil); err != nil {
		log.Fatal("dispatch: ", err)
	}

	dl := <-dead
	fmt.Printf("dead-lettered %q: %s\n", dl.Name, dl.Error)

	if _, err := runner.Dispatch(ctx, "charge-card", map[string]string{"order": "ord-1"}); err != nil {
		log.Fatal("dispatch: ", err)
	}

	dl = <-dead
	fmt.Printf("dead-lettered %q after %d attempt(s): %s\n", dl.Name, dl.Attempt, dl.Error)
}
```

```bash
go run ./jobs
```

```text
2026/12/08 12:24:49 WARN jobs: retrying name=send-welcome attempt=1 next_in=50ms
delivered to ada@example.com after 2 attempt(s)
2026/12/08 12:24:50 WARN jobs: unknown job name=no-such-job msg_id=m5
dead-lettered "no-such-job": unknown job "no-such-job"
2026/12/08 12:24:50 WARN jobs: retrying name=charge-card attempt=1 next_in=50ms
2026/12/08 12:24:50 WARN jobs: retrying name=charge-card attempt=2 next_in=100ms
2026/12/08 12:24:50 ERROR jobs: exhausted retries name=charge-card attempt=3 error="card declined"
dead-lettered "charge-card" after 3 attempt(s): card declined
```

The runner's decision table is the contract ([[Queue jobs]] carries the
authoritative version):

| Situation | Outcome |
|---|---|
| Handler returns `nil` | Acknowledged. |
| Handler panics | Recovered, treated as an error (`job panic: …`). |
| Handler errors and `attempt < max` | Republished with `attempt+1` after a backoff; the original is acknowledged. |
| Handler errors and `attempt >= max` | Dead-lettered, then acknowledged (or dropped when `DeadLetterTopic` is empty). |
| Job name has no handler | Dead-lettered immediately. |
| Envelope is not valid JSON | Dead-lettered immediately. |
| Republish fails | The original is not acknowledged, so the queue redelivers it. |

The backoff is `BaseBackoff * 2^(attempt-1)` capped at `MaxBackoff`, so the
defaults (1s base, 5m ceiling) wait 1s after attempt 1, 2s after attempt 2, 4s
after attempt 3, and so on.
`MaxAttempts` counts the first try: with `3`, attempts 1 and 2 can fail and
attempt 3 is the last. The retry check happens before the delay is computed,
which is why `charge-card` above shows waits of 50ms and 100ms and then stops.

Three details that change how you write handlers:

- **A retry is a new message.** The runner publishes `attempt+1` and
  acknowledges the original. A crash between the publish and the
  acknowledgement produces two copies, so an idempotent handler is mandatory.
- **Dead-lettering is best effort.** A failed publish to the dead-letter topic
  is logged, not retried; the original message is already gone.
- **`MaxAttempts: 0` means 3, not "never".** A negative value retries forever
  and is not recommended. `DispatchOptions{MaxAttempts: n}` overrides the
  runner default for one job and travels in the envelope.

The runner logs retries, unknown names, exhausted attempts, decode failures
and failed republishes through `hex/log`. An app whose log level admits
warnings (`warn`, `info` or `debug`) sees them; a library test that never calls
`log.Init` still gets them from Go's default `slog` handler.

## Wire the runner into the app lifecycle

A runner needs its handlers registered before it starts and a `Stop` during
shutdown. Both belong to the application, which is why there is no job-layer
provider in the framework: write a small provider of your own.

```go
// provider/main.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/queue"
	"github.com/jordanbrauer/hex/queue/jobs"
	queueprovider "github.com/jordanbrauer/hex/queue/provider"
)

// jobsProvider owns one job Runner: it binds the runner lazily during
// Register, starts consuming during Boot, and drains on Shutdown.
type jobsProvider struct {
	provider.Base

	runner *jobs.Runner
	ran    chan struct{}
}

func (p *jobsProvider) Register(app provider.Application) error {
	app.Singleton("jobs", func(*container.Container) (any, error) {
		q, err := container.Make[queue.Queue](app, "queue")
		if err != nil {
			return nil, err
		}

		p.runner = jobs.NewRunner(q, jobs.Options{
			Topic:           "app.jobs",
			DeadLetterTopic: "app.jobs.dead",
			MaxAttempts:     3,
		})

		p.runner.Register("send-welcome", func(_ context.Context, payload json.RawMessage) error {
			var msg struct {
				Email string `json:"email"`
			}

			if err := json.Unmarshal(payload, &msg); err != nil {
				return err
			}

			fmt.Println("job ran: welcome", msg.Email)
			close(p.ran)

			return nil
		})

		return p.runner, nil
	})

	return nil
}

func (p *jobsProvider) Boot(ctx context.Context, app provider.Application) error {
	runner, err := container.Make[*jobs.Runner](app, "jobs")
	if err != nil {
		return err
	}

	return runner.Start(ctx)
}

func (p *jobsProvider) Shutdown(ctx context.Context, app provider.Application) error {
	if p.runner == nil {
		return nil
	}

	return p.runner.Stop(ctx)
}

func main() {
	ctx := context.Background()

	kernel := hex.New()

	// Every Register runs before any Boot, so the job factory can resolve
	// "queue" whichever order these two providers are registered in.
	runnerProvider := &jobsProvider{ran: make(chan struct{})}

	if err := kernel.Register(&queueprovider.Provider{}, runnerProvider); err != nil {
		fmt.Println("register:", err)

		return
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		fmt.Println("bootstrap:", err)

		return
	}

	runner, err := container.Make[*jobs.Runner](kernel, "jobs")
	if err != nil {
		fmt.Println("make:", err)

		return
	}

	if _, err := runner.Dispatch(ctx, "send-welcome", map[string]string{"email": "ada@example.com"}); err != nil {
		fmt.Println("dispatch:", err)

		return
	}

	<-runnerProvider.ran

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := kernel.Shutdown(shutdownCtx); err != nil {
		fmt.Println("shutdown:", err)
	}

	fmt.Println("app shut down")
}
```

```bash
go run ./provider
```

```text
job ran: welcome ada@example.com
app shut down
```

The `queueprovider` alias is forced: that package is named `provider` and so is
`hex/provider`.

Three lifecycle rules make this provider safe:

- **Registration order is flexible, presence is not.** All provider `Register`
  calls finish before any `Boot`, so the lazy factory resolves `"queue"`
  whichever order the two providers were registered in. The queue provider
  must be registered, or the factory's `Make` fails during Bootstrap.
- **Bind, do not construct, in `Register`.** The runner and its handler map are
  built inside the singleton factory, so `Register` does no container
  resolution and no I/O.
- **Resolve in `Boot`, stop in `Shutdown`.** `Boot` resolves the singleton and
  calls `Start`; `Shutdown` calls `Stop` with the app's shutdown context.
  `Stop` waits for the in-flight job, so a deadline on that context is the
  drain budget.

The program waits on the handler's `ran` channel rather than a sleep, so the
job has started before shutdown and `Stop` has something to wait for.

That last point is the whole shutdown story. `Stop` closes the subscription and
waits for the job already running; the queue's `Close` does the same for every
subscription it owns, and the memory backend drops whatever it never
delivered. Give shutdown a deadline — an unbounded context turns a stuck
handler into a hung process.

Concurrency is bounded by the number of runners, because one runner runs one
job at a time. Two runners over one topic are competing consumers, and the
queue hands each of them a different message:

```go
// lifecycle/main.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jordanbrauer/hex/queue/jobs"
	"github.com/jordanbrauer/hex/queue/memory"
)

func main() {
	concurrency()
	drain()
}

// concurrency shows that one runner handles one job at a time, so two
// runners over one topic process two jobs at once.
func concurrency() {
	ctx := context.Background()

	q := memory.New(memory.Options{})
	defer func() { _ = q.Close(ctx) }()

	var (
		mu       sync.Mutex
		inFlight int
		peak     int
		done     = make(chan struct{}, 2)
	)

	handler := func(context.Context, json.RawMessage) error {
		mu.Lock()

		inFlight++
		if inFlight > peak {
			peak = inFlight
		}

		mu.Unlock()

		time.Sleep(100 * time.Millisecond)

		mu.Lock()
		inFlight--
		mu.Unlock()

		done <- struct{}{}

		return nil
	}

	runners := make([]*jobs.Runner, 2)
	for i := range runners {
		runners[i] = jobs.NewRunner(q, jobs.Options{Topic: "reports", MaxAttempts: 1})
		runners[i].Register("render", handler)
	}

	// Dispatch before starting: the jobs wait in the queue until a runner
	// subscribes, and the queue splits them across competing consumers.
	for _, id := range []string{"r1", "r2"} {
		if _, err := runners[0].Dispatch(ctx, "render", map[string]string{"id": id}); err != nil {
			log.Fatal("dispatch: ", err)
		}
	}

	for _, r := range runners {
		if err := r.Start(ctx); err != nil {
			log.Fatal("start: ", err)
		}
	}

	for range runners {
		<-done
	}

	mu.Lock()
	fmt.Println("runners: 2, peak concurrent jobs:", peak)
	mu.Unlock()

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	for _, r := range runners {
		if err := r.Stop(stopCtx); err != nil {
			log.Fatal("stop: ", err)
		}
	}
}

// drain shows that Stop waits for the job already running before it
// returns, so a shutdown context bounds the wait.
func drain() {
	ctx := context.Background()

	q := memory.New(memory.Options{})
	defer func() { _ = q.Close(ctx) }()

	runner := jobs.NewRunner(q, jobs.Options{Topic: "reports"})

	started := make(chan struct{})
	finished := make(chan struct{})

	runner.Register("slow-report", func(context.Context, json.RawMessage) error {
		close(started)

		time.Sleep(150 * time.Millisecond)
		close(finished)

		return nil
	})

	if err := runner.Start(ctx); err != nil {
		log.Fatal("start: ", err)
	}

	if _, err := runner.Dispatch(ctx, "slow-report", nil); err != nil {
		log.Fatal("dispatch: ", err)
	}

	<-started

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()

	if err := runner.Stop(stopCtx); err != nil {
		log.Fatal("stop: ", err)
	}

	elapsed := time.Since(start)

	select {
	case <-finished:
		fmt.Println("Stop waited for the in-flight job:", elapsed >= 150*time.Millisecond)
	default:
		fmt.Println("Stop returned before the handler finished")
	}
}
```

```bash
go run ./lifecycle
```

```text
runners: 2, peak concurrent jobs: 2
Stop waited for the in-flight job: true
```

There is no per-subscription concurrency knob (ADR-0010,
`docs/adr/0010-pool-wraps-pond.md`). Choose the shape deliberately:

- **Several runners** in one process or across hosts: simple, uses competing
  consumers, and each runner is one job at a time.
- **A [[Pool]] inside the handler** when one job fans out into parallel work
  but the queue should still deliver one message at a time.
- **A larger `MaxAttempts` plus idempotent handlers** rather than retrying a
  job whose failure is permanent: an exhausted job is routed, not lost.

`Start` twice returns `jobs: already started`. `Stop` on a runner that never
started returns `nil`, and a later `Start` resubscribes.

## Test events and jobs deterministically

The bus and the memory queue need no broker, so tests can use the real
implementations. The pattern is always the same: register a fake handler,
synchronise on a channel, and assert an observable fact (attempt count, order,
dead-letter payload) instead of sleeping.

The code under test is a small checkout service that announces a payment and
queues a receipt:

```go
// checkout/checkout.go
// Package checkout is a worked example: paying an order announces an event
// and queues a receipt job.
package checkout

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/queue/jobs"
)

// Receipt is the job payload.
type Receipt struct {
	OrderID string `json:"order_id"`
}

// Announcer publishes in-process events. *events.Bus satisfies it.
type Announcer interface {
	Emit(event string, data ...any) error
}

// Dispatcher queues jobs. *jobs.Runner satisfies it.
type Dispatcher interface {
	Dispatch(ctx context.Context, name string, payload any, opts ...jobs.DispatchOptions) (string, error)
}

// Service pays orders.
type Service struct {
	bus  Announcer
	jobs Dispatcher
}

// New wires the service to its event bus and job dispatcher.
func New(bus Announcer, jobs Dispatcher) *Service {
	return &Service{bus: bus, jobs: jobs}
}

// Paid announces the payment, then queues a receipt job. An event failure
// stops the call: the queue never sees an unpaid order.
func (s *Service) Paid(ctx context.Context, orderID string) error {
	if err := s.bus.Emit("order.paid", orderID); err != nil {
		return fmt.Errorf("announce order %s: %w", orderID, err)
	}

	if _, err := s.jobs.Dispatch(ctx, "send-receipt", Receipt{OrderID: orderID}); err != nil {
		return fmt.Errorf("queue receipt for %s: %w", orderID, err)
	}

	return nil
}
```

The tests are black-box (`package checkout_test`), and every long-lived
resource is closed through a helper with a bounded context:

```go
// checkout/checkout_test.go
package checkout_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"example.com/asyncdemo/checkout"

	"github.com/jordanbrauer/hex/events"
	"github.com/jordanbrauer/hex/queue"
	"github.com/jordanbrauer/hex/queue/jobs"
	"github.com/jordanbrauer/hex/queue/memory"
)

// newQueue returns a memory queue that is closed when the test ends.
func newQueue(t *testing.T) *memory.Queue {
	t.Helper()

	q := memory.New(memory.Options{PollInterval: 5 * time.Millisecond})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		if err := q.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	return q
}

// newRunner returns a Runner over q, stopped when the test ends.
func newRunner(t *testing.T, q queue.Queue, opts jobs.Options) *jobs.Runner {
	t.Helper()

	r := jobs.NewRunner(q, opts)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		if err := r.Stop(ctx); err != nil {
			t.Errorf("Stop: %v", err)
		}
	})

	return r
}

func TestBus_EmitRunsEverySubscriberAndReturnsTheFirstError(t *testing.T) {
	bus := events.New()
	smtp := errors.New("smtp down")

	var ran []string

	bus.On("order.paid", func(...any) error { ran = append(ran, "audit"); return nil })
	bus.On("order.paid", func(...any) error { ran = append(ran, "mailer"); return smtp })
	bus.On("order.paid", func(...any) error { ran = append(ran, "analytics"); return nil })

	err := bus.Emit("order.paid", "ord-1")
	if !errors.Is(err, smtp) {
		t.Fatalf("Emit returned %v, want %v", err, smtp)
	}

	want := []string{"audit", "mailer", "analytics"}
	if !slices.Equal(ran, want) {
		t.Fatalf("subscribers ran as %v, want %v", ran, want)
	}
}

func TestBus_unsubscribeStopsDelivery(t *testing.T) {
	bus := events.New()

	calls := 0
	unsubscribe := bus.On("order.paid", func(...any) error { calls++; return nil })

	if err := bus.Emit("order.paid", "ord-1"); err != nil {
		t.Fatalf("Emit: %v", err)
	}

	unsubscribe()
	unsubscribe() // idempotent

	if err := bus.Emit("order.paid", "ord-2"); err != nil {
		t.Fatalf("Emit: %v", err)
	}

	if calls != 1 {
		t.Fatalf("subscriber ran %d times, want 1", calls)
	}
}

func TestService_PaidAnnouncesTheOrderAndQueuesAReceipt(t *testing.T) {
	ctx := t.Context()

	var announced []string

	bus := events.New()
	bus.On("order.paid", func(data ...any) error {
		announced = append(announced, data[0].(string))

		return nil
	})

	q := newQueue(t)
	runner := newRunner(t, q, jobs.Options{Topic: "app.jobs", MaxAttempts: 1})

	queued := make(chan checkout.Receipt, 1)
	runner.Register("send-receipt", func(_ context.Context, payload json.RawMessage) error {
		var r checkout.Receipt
		if err := json.Unmarshal(payload, &r); err != nil {
			return err
		}

		queued <- r

		return nil
	})

	if err := runner.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if err := checkout.New(bus, runner).Paid(ctx, "ord-1"); err != nil {
		t.Fatalf("Paid: %v", err)
	}

	if !slices.Equal(announced, []string{"ord-1"}) {
		t.Fatalf("announced %v, want [ord-1]", announced)
	}

	select {
	case r := <-queued:
		if r.OrderID != "ord-1" {
			t.Fatalf("queued receipt for %q, want ord-1", r.OrderID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("receipt job never ran")
	}
}

func TestRunner_retriesTheJobUntilItSucceeds(t *testing.T) {
	ctx := t.Context()

	q := newQueue(t)
	runner := newRunner(t, q, jobs.Options{
		MaxAttempts: 3,
		BaseBackoff: 10 * time.Millisecond,
		MaxBackoff:  20 * time.Millisecond,
	})

	var attempts int

	done := make(chan struct{})

	runner.Register("send-receipt", func(context.Context, json.RawMessage) error {
		attempts++
		if attempts < 3 {
			return errors.New("smtp busy")
		}

		close(done)

		return nil
	})

	if err := runner.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if _, err := runner.Dispatch(ctx, "send-receipt", checkout.Receipt{OrderID: "ord-1"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("job never succeeded after %d attempt(s)", attempts)
	}

	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

// deadLetter is the payload a Runner publishes to its dead-letter topic.
type deadLetter struct {
	jobs.Envelope
	OriginalID string `json:"original_id"`
	Error      string `json:"error"`
}

func TestRunner_deadLettersTheJobAfterMaxAttempts(t *testing.T) {
	ctx := t.Context()

	q := newQueue(t)
	runner := newRunner(t, q, jobs.Options{
		Topic:           "app.jobs",
		DeadLetterTopic: "app.jobs.dead",
		MaxAttempts:     2,
		BaseBackoff:     10 * time.Millisecond,
	})

	dead := make(chan deadLetter, 1)

	sub, err := q.Subscribe(ctx, "app.jobs.dead", func(_ context.Context, msg *queue.Message) error {
		var dl deadLetter
		if err := json.Unmarshal(msg.Body, &dl); err != nil {
			return err
		}

		dead <- dl

		return nil
	})
	if err != nil {
		t.Fatalf("subscribe dead-letter topic: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		if err := sub.Close(ctx); err != nil {
			t.Errorf("close dead-letter subscription: %v", err)
		}
	})

	runner.Register("send-receipt", func(context.Context, json.RawMessage) error {
		return errors.New("smtp down")
	})

	if err := runner.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if _, err := runner.Dispatch(ctx, "send-receipt", checkout.Receipt{OrderID: "ord-1"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	select {
	case dl := <-dead:
		if dl.Name != "send-receipt" {
			t.Fatalf("dead-lettered %q, want send-receipt", dl.Name)
		}

		if dl.Attempt != 2 {
			t.Fatalf("dead-letter attempt = %d, want 2", dl.Attempt)
		}

		if dl.Error != "smtp down" {
			t.Fatalf("dead-letter error = %q, want %q", dl.Error, "smtp down")
		}

		if dl.OriginalID == "" {
			t.Fatal("dead-letter is missing original_id")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("job was never dead-lettered")
	}
}
```

```bash
go test -v ./checkout
```

```text
=== RUN   TestBus_EmitRunsEverySubscriberAndReturnsTheFirstError
--- PASS: TestBus_EmitRunsEverySubscriberAndReturnsTheFirstError (0.00s)
=== RUN   TestBus_unsubscribeStopsDelivery
--- PASS: TestBus_unsubscribeStopsDelivery (0.00s)
=== RUN   TestService_PaidAnnouncesTheOrderAndQueuesAReceipt
--- PASS: TestService_PaidAnnouncesTheOrderAndQueuesAReceipt (0.00s)
=== RUN   TestRunner_retriesTheJobUntilItSucceeds
2026/12/08 12:25:53 WARN jobs: retrying name=send-receipt attempt=1 next_in=10ms
2026/12/08 12:25:53 WARN jobs: retrying name=send-receipt attempt=2 next_in=20ms
--- PASS: TestRunner_retriesTheJobUntilItSucceeds (0.04s)
=== RUN   TestRunner_deadLettersTheJobAfterMaxAttempts
2026/12/08 12:25:53 WARN jobs: retrying name=send-receipt attempt=1 next_in=10ms
2026/12/08 12:25:53 ERROR jobs: exhausted retries name=send-receipt attempt=2 error="smtp down"
--- PASS: TestRunner_deadLettersTheJobAfterMaxAttempts (0.01s)
PASS
ok  	example.com/asyncdemo/checkout	0.245s
```

The tests assert the guarantees, not the implementation:

- **Events:** subscriber order, the first error returned, every subscriber ran,
  and unsubscribe is idempotent. No fake bus is needed; the real bus is cheap
  and synchronous, so the assertions are plain reads after `Emit`.
- **Queue/jobs:** a failing handler is attempted exactly `MaxAttempts` times,
  the dead-letter envelope carries `attempt`, `error` and `original_id`, and
  the payload reaches a fake handler unchanged.
- **Timing:** the backoff is set to milliseconds, and every wait on a
  goroutine has a two-second `time.After` guard with a useful failure message.
  Nothing calls `time.Sleep` to wait for a result.
- **Shutdown:** `newQueue` and `newRunner` register `t.Cleanup` that closes
  with a one-second deadline, so a leaked goroutine fails the test rather than
  hanging the suite.

The same tests pass under the race detector:

```bash
go test -race ./checkout
```

```text
ok  	example.com/asyncdemo/checkout	1.281s
```

Do not assert `EmitAsync` by capturing log output. Log records are
interleaved, timestamped and handler-dependent; assert the observable effect
(a channel close, a recorded value) and let [[Logging]] own formatting.

For action and service tests that only need to assert side effects rather than
exercise delivery, `hextest` offers drop-in helpers on the real seams:

```go
rec := hextest.NewEventRecorder(t, app.Events(), "order.paid")
q := hextest.NewRecordingQueue(t)
runner := jobs.NewRunner(q, jobs.Options{Topic: "jobs"})

// call the action/service with runner
rec.AssertEmitted("order.paid")
messages := q.AssertPublished("jobs")
// messages[0].ID, .Topic, .Body, .Options
```

`NewEventRecorder` watches only the names you pass, keeps existing subscribers,
and unsubscribes in `t.Cleanup`. `NewRecordingQueue` records publishes and
options without delivering, so use `queue/memory` when the test needs retries or
consumers. See [[App in tests]].

## Know the pitfalls

- **Events are not a queue.** A bus emission is lost if the process exits
  mid-dispatch, `EmitAsync` is never retried, and no handler is persisted.
  If the work must survive a crash, use a queue from the start.
- **Events and `Dispatch` are not one transaction.** A subscriber may have
  run before `Dispatch` fails, so a retry of the whole operation replays the
  event. Make subscribers idempotent, or move the side effect behind the job.
- **Ordering is per topic and only for ready messages.** A delayed message
  becomes visible later and lands behind messages already waiting. Jobs
  republished on backoff do the same, so never rely on global ordering across
  retries.
- **One handler per subscription, one job per runner.** Concurrency comes from
  competing subscriptions/processes, not from a knob. A slow handler occupies
  its runner; scale with more runners or a [[Pool]] inside the handler.
- **Shutdown has two waits.** `Runner.Stop` waits for the in-flight job and
  `Queue.Close` waits for every subscription; both honour the context you
  pass. The memory backend then drops undelivered messages, while SQLite keeps
  them for the next process. Size the shutdown deadline for your slowest job.
- **`EmitAsync` outlives shutdown.** The bus has no drain. A fire-and-forget
  side effect can be lost when the process exits; use it for best-effort
  notifications, not for writes you must keep.
- **Error means retry.** Return an error for a transient failure (network,
  lock contention) and `nil` for a permanent one you have handled or logged.
  A validation error that can never succeed should be dead-lettered quickly
  with a small `MaxAttempts`, not retried on a schedule.
- **Duplicate delivery is normal.** The queue is at-least-once, and the job
  layer's republish-then-acknowledge window can create a second copy. Key the
  handler's work on a business identifier and make the write idempotent. The
  envelope's `ID` field is reserved and never populated; use the payload.
- **Choose persistence per environment.** Memory is right for tests and
  single-process tools; it is not durable and `Close` discards pending work.
  SQLite is right for a single node that must survive restarts; it is not a
  clustered broker, and its schema is the application's to create. Keep the
  driver choice in code through `queueprovider.Backend`, and give SQLite WAL
  plus a busy timeout.
- **A job handler's context is the subscription's.** Request-scoped values do
  not travel through a queue or a job envelope. Pass the identifiers you need
  in the payload, and treat the handler context as cancellation for shutdown,
  not as the caller's deadline.

## Where to go next

- [[Events]] — the full `Bus` contract, the Lua `events` module, and the
  error-reporting details.
- [[Queue]] — driver options, SQLite schema and pooling, and the queue
  provider.
- [[Queue jobs]] — the envelope, every `Options` field, and the exact retry
  decision table.
- [[Configuration]] — the `log.*` keys and CUE validation for provider config.
- [[Logging]] — where retry, dead-letter and async-event failures are written.
- [[Providers]] — the Register → Boot → Shutdown contract behind the runner
  provider.
- [[Pool]] — bounded parallelism inside one job.
- [[Scheduled jobs]] — recurring work with `hex/cron`, which is a trigger, not
  a queue.
- [[Database and migrations]] — the SQLite setup if the durable queue shares
  the app's database.
- [Guides](/guides/) — the rest of the task-oriented walkthroughs; the
  deployment guide will live in that section, and [[Releasing hex]] covers
  shipping the binary and its configuration today.
