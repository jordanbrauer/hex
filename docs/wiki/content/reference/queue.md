---
title: Queue
summary: "The topic-oriented Queue interface for asynchronous, cross-process delivery: publish, delay, dedup, competing consumers, the memory and SQLite drivers, and the provider."
aliases: [queue, hex/queue, message queue, topic, publish, subscribe, consumer, worker, sqlite queue, memory queue, hex/queue/sqlite, hex/queue/memory, dedup]
tags: [reference, queue]
verified_until: 2027-06-08
infobox:
  package: "`hex/queue`"
  provider: "`hex/queue/provider`"
  related: "`hex/queue/jobs`, [[Providers]], [[Database]], [[Lua bindings]]"
---

# Queue

`hex/queue` is a driver-agnostic message queue for asynchronous delivery. A
`Queue` publishes byte messages to a topic and hands them to subscribers of that
topic, one handler call at a time per subscription, with at-least-once delivery.

The layering is deliberate (ADR-0009, `docs/adr/0009-queue-layered-model.md`):
this page covers the generic transport, and [[Queue jobs]] sits on top with named
jobs, typed payloads, retries, backoff, and dead-letter routing. Backends
implement the small `Queue` interface and get the job layer for free.

A queue is not the event bus. `hex/events` is synchronous, in-process pub/sub
with no persistence; `hex/queue` is asynchronous, durable when the backend is, and
cross-process. Use the bus for "something happened in this process"; use a queue
when a producer must not wait for a consumer, when the consumer may be another
process, or when a message may need redelivery.

## When to use it

- To hand work to a background consumer: emails, thumbnails, imports, webhooks.
- Between processes or hosts, where the producer and consumer share nothing but
  the backend.
- Through `hex/queue/provider` when the app can live with the in-process memory
  backend (tests, single-process tools), or with a `Backend` hook for SQLite and
  anything else.
- As the transport under [[Queue jobs|the jobs layer]] when you want retry policy
  and dead-lettering without writing an envelope format.

Do not use it as a lock, a scheduler, or a request queue for one goroutine. It is
a delivery mechanism with at-least-once semantics; handlers must be idempotent.

## The mental model

```text
Publish(topic, body, opts)                 Subscribe(topic, handler)
  │  Delay, DedupKey, Metadata               │  returns a Subscription
  └── the body waits until a consumer        └── each message delivered to one
      of that topic takes it                     subscriber (competing consumers)

handler returns nil   → acknowledged, message removed
handler returns error → redelivered (bounded by the backend's MaxRetries)
                        MaxRetries caps total attempts, not extra retries
handler panics        → recovered, treated as an error
```

`Message` carries the envelope the backend knows:

| Field | Meaning |
|---|---|
| `ID` | Backend-specific identifier; opaque to consumers. |
| `Topic` | The topic the message was published to. |
| `Body` | The raw payload. |
| `Attempts` | `1` on first delivery, incremented on each redelivery. |
| `EnqueuedAt` | When `Publish` accepted it. |
| `DeliverAt` | When the message became (or will become) visible. The interface documents the zero value as "immediate", but both shipped backends stamp the publish time on an immediate message rather than leaving it zero. |
| `Metadata` | Backend-specific fields (receipt handles, offsets). Opaque. |

`PublishOptions` tunes one publish:

| Field | Meaning |
|---|---|
| `Delay` | Defer visibility for at least this long. Zero means immediate. |
| `DedupKey` | Ask the backend to collapse duplicates carrying the same key. Backends without support ignore it silently. |
| `Metadata` | Attach routing hints for consumers; backend-specific keys pass through. |

Delivery guarantees, stated plainly:

- **At least once.** A handler that errors, panics, or crashes the process can
  see the same message again. Idempotency is the handler's job.
- **Competing consumers.** Several subscriptions on one topic split the stream;
  each message goes to exactly one of them (modulo redelivery).
- **Per-topic FIFO** in the shipped backends, but only for messages that are
  ready at the same time. A delayed message that becomes visible later does not
  reorder the messages already waiting.
- **Delayed delivery is polled**, not scheduled on a timer per message, so the
  resolution of `Delay` is the backend's poll interval.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Queue` | `type Queue interface` | `Publish`, `Subscribe`, `Close`. Implementations must be safe for concurrent use. |
| `Publish` | `Publish(ctx context.Context, topic string, body []byte, opts ...PublishOptions) (string, error)` | Returns the message ID. |
| `Subscribe` | `Subscribe(ctx context.Context, topic string, handler Handler) (Subscription, error)` | Returns immediately; the consumer runs in the background. |
| `Handler` | `func(ctx context.Context, msg *Message) error` | `nil` acknowledges; an error signals redelivery. |
| `Subscription` | `type Subscription interface` | `Close(ctx) error` stops this consumer; `Topic() string`. |
| `Message`, `PublishOptions` | structs | See the tables above. |
| `ErrClosed` | `error` | Returned by `Publish`/`Subscribe` after `Close`. |

`Queue.Close` stops every subscription and releases resources. Closing one
`Subscription` leaves the others running — that is how a worker drains one topic
while another keeps consuming.

## The memory driver

`hex/queue/memory` is the in-process backend: no files, no durability, nothing to
configure. It is the default for tests and single-process tools.

| `Options` field | Default | Meaning |
|---|---|---|
| `MaxRetries` | `0` (unlimited) | Cap on delivery attempts per message (`Attempts >= MaxRetries` drops it). `0` retries forever. |
| `RetryDelay` | `0` (immediate) | Wait before a failed message is redelivered. |
| `PollInterval` | `50ms` | How often delayed messages are promoted to ready. |

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(opts Options) *Queue` | Starts background pollers lazily, per topic. |
| `PendingCount` | `func (q *Queue) PendingCount() int` | Ready plus delayed messages across topics; diagnostics, not part of `Queue`. |

Semantics:

- **Messages published before a subscriber exists are kept** on the topic and
  delivered when a consumer arrives. `Close` drops whatever is still pending.
- **Delivery is round-robin across competing subscribers**, one handler call at
  a time per subscription (with at most one message queued behind the running
  one), so a slow handler does not starve its peers.
- **A failed message is requeued** — after `RetryDelay` when set, immediately
  otherwise — until its attempt count reaches `MaxRetries`, at which point it is
  dropped. `MaxRetries` counts attempts, not retries: `MaxRetries: 2` means one
  retry and then a drop. Dropping is silent: there is no dead-letter topic here,
  which is exactly what [[Queue jobs]] adds.
- **Handler panics are recovered** and treated as errors, so a bad handler cannot
  kill the consumer goroutine.
- **`DedupKey` is ignored.** The memory backend has no duplicate window.

## The SQLite driver

`hex/queue/sqlite` is the durable, single-node backend. Messages live in a
`queue_messages` table, survive a process restart, and are deleted when a handler
acknowledges them — on success, or when `MaxRetries` drops the message.

| `Options` field | Default | Meaning |
|---|---|---|
| `PollInterval` | `200ms` | How often subscribers scan for new messages. Lower is lower latency, higher load. |
| `MaxRetries` | `0` (unlimited) | Cap on delivery attempts (`Attempts >= MaxRetries` drops); `0` retries forever. |
| `RetryDelay` | `0` (immediate) | Wait before a failed message is redelivered. |
| `VisibilityTimeout` | `30s` | How long a claimed message stays hidden from other consumers before it is assumed abandoned and made visible again. |

| Symbol | Signature | Notes |
|---|---|---|
| `Init` | `func Init(ctx context.Context, db *sql.DB) error` | Creates the schema. Idempotent (`IF NOT EXISTS`). |
| `New` | `func New(db *sql.DB, opts Options) *Queue` | Wraps an existing `*sql.DB`; call `Init` first. |

Semantics:

- **Claim, then delete.** A subscriber claims a row inside a transaction
  (stamping `claimed_at` and a per-instance `claimed_by`), runs the handler, and
  deletes the row on success. An error clears the claim and defers the row by
  `RetryDelay`; a message whose attempt count reaches `MaxRetries` is deleted,
  matching the memory backend's "drop" behaviour.
- **A crashed consumer's message comes back** after `VisibilityTimeout`, because
  the claim expires rather than being an ownership token that must be released.
- **`DedupKey` is enforced** by a unique index on `(topic, dedup_key)`: a second
  publish with the same key returns the existing message ID instead of inserting.
- **The schema is the application's to create.** `Init` is the quick path; an app
  that already runs migrations can fold `schema.sql` (embedded in the package)
  into its own migration set instead.
- **`*sql.DB` ownership stays with the caller.** `Queue.Close` stops consumers and
  leaves the pool open, consistent with [[Database]].

Two SQLite footguns apply here verbatim:

- `:memory:` is **per connection**. If the pool hands `Init` one connection and a
  subscriber another, the subscriber sees no schema. Use `MaxOpenConns: 1` with
  `:memory:`, or a file.
- Concurrent writers hit `SQLITE_BUSY` unless WAL mode and a busy timeout are on.
  Put them in the DSN:
  `"file:queue.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"`.

## Provider

`hex/queue/provider` binds one `Queue` into the container.

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"queue"` | Container name for the queue. |
| `Backend` | `nil` | `func() queue.Queue`; when set it wins, otherwise the memory backend is used. |

There is no config namespace: the provider deliberately keeps queue selection in
code, matching the framework's "no driver imports in the core" rule
(ADR-0004's pattern, applied to queues). The SQLite backend needs an action that
configuration cannot express anyway — a schema init on a `*sql.DB` that already
exists.

```go
func sqliteQueue(conn *sql.DB) *queueprovider.Provider {
	return &queueprovider.Provider{
		Backend: func() queue.Queue {
			return sqlite.New(conn, sqlite.Options{VisibilityTimeout: 30 * time.Second})
		},
	}
}
```

Lifecycle notes:

- **`Register` builds the queue**, so a `Backend` hook runs during the
  registration phase and must not block on I/O.
- **`Shutdown` closes the queue**, which stops subscribers and waits for in-flight
  handlers up to the shutdown context's deadline. Give `hex.App`'s shutdown
  context a non-zero deadline rather than an unbounded one.
- **The Lua module is publish-only** and installed from `Register` when a shared
  `hex/lua` environment is bound. Go-side subscribers see Lua-published messages
  immediately; subscribing *from* Lua is not implemented. See [[Lua bindings]].
- **There is no concurrency knob.** One subscription runs one handler at a time.
  ADR-0010 records why a `SubscribeOptions{Concurrency: N}` is deferred; until it
  lands, wrap the handler body in a [[Pool]] submission, or run several
  subscriptions/processes and let competing consumers split the stream.

## Example: publish, consume, delay with the memory backend

```go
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

	// Publishing before a subscriber exists is not an error: the message
	// waits on the topic until a consumer arrives.
	id, err := q.Publish(ctx, "emails", []byte(`{"to":"ada@example.com"}`))
	if err != nil {
		log.Fatal("publish: ", err)
	}

	fmt.Println("published", id)

	delivered := make(chan string, 4)

	sub, err := q.Subscribe(ctx, "emails", func(_ context.Context, msg *queue.Message) error {
		delivered <- fmt.Sprintf("%s (attempt %d)", msg.Body, msg.Attempts)

		return nil
	})
	if err != nil {
		log.Fatal("subscribe: ", err)
	}

	fmt.Println("delivered", <-delivered)

	if err := sub.Close(ctx); err != nil {
		log.Fatal("close subscription: ", err)
	}

	// A delayed publish becomes visible after the delay, not immediately.
	const delay = 200 * time.Millisecond

	late, err := q.Subscribe(ctx, "reminders", func(_ context.Context, msg *queue.Message) error {
		delivered <- string(msg.Body)

		return nil
	})
	if err != nil {
		log.Fatal("subscribe: ", err)
	}

	start := time.Now()

	if _, err := q.Publish(ctx, "reminders", []byte("ping"), queue.PublishOptions{Delay: delay}); err != nil {
		log.Fatal("publish: ", err)
	}

	fmt.Printf("delayed %q, full delay elapsed: %t\n", <-delivered, time.Since(start) >= delay)

	if err := late.Close(ctx); err != nil {
		log.Fatal("close subscription: ", err)
	}
}
```

```text
published m1
delivered {"to":"ada@example.com"} (attempt 1)
delayed "ping", full delay elapsed: true
```

Message IDs are backend-specific — `m1` is the memory backend's sequence number,
not something to parse.

## Example: durability with the SQLite backend

The message survives the consumer that was about to handle it. The first queue is
closed without consuming, a second queue is opened over the same database, and
the message is delivered there:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/db"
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

	conn, err := db.Open(ctx, db.Config{
		Driver:       "sqlite",
		DSN:          dsn,
		MaxOpenConns: 4,
	})
	if err != nil {
		log.Fatal("open: ", err)
	}

	defer func() { _ = conn.Close() }()

	if err := sqlite.Init(ctx, conn); err != nil {
		log.Fatal("init: ", err)
	}

	first := sqlite.New(conn, sqlite.Options{PollInterval: 50 * time.Millisecond})

	if _, err := first.Publish(ctx, "reports", []byte("monthly.csv")); err != nil {
		log.Fatal("publish: ", err)
	}

	// Stop the first consumer; the message stays in the database.
	if err := first.Close(ctx); err != nil {
		log.Fatal("close: ", err)
	}

	second := sqlite.New(conn, sqlite.Options{PollInterval: 50 * time.Millisecond})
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

```text
redelivered after restart: monthly.csv
```

## Testing queued messages

`hextest.NewRecordingQueue(t)` is a `queue.Queue` double that captures publishes
without delivering them, so action and service tests can inspect job envelopes
and options directly:

```go
q := hextest.NewRecordingQueue(t)
runner := jobs.NewRunner(q, jobs.Options{Topic: "jobs"})

_, err := runner.Dispatch(ctx, "send-receipt", Receipt{OrderID: "ord-1"})
messages := q.AssertPublished("jobs")
// messages[0].ID, .Topic, .Body, .Options
```

Published messages receive sequential IDs (`m1`, `m2`, …), copy the body and
metadata, and expose `Delay`, `DedupKey`, and `Metadata` from the captured
options. `Messages()`, `MessagesFor(topic)`, `AssertPublished(topic)`, and
`AssertPublishedCount(topic, n)` are safe for concurrent use and return copies.
`Subscribe` accepts handlers for wiring compatibility but never delivers; use
`hex/queue/memory` when a test needs consumption, retries, or competing
consumers. `Close` runs in `t.Cleanup` and makes later publishes return
`queue.ErrClosed`. See [[App in tests]].

## Lua

The `queue` module is publish-only in v1:

```lua
local queue = require("queue")

local id, err = queue.publish("emails", '{"to":"ada@example.com"}')
```

Bodies are strings, so structured payloads are JSON-encoded by the script. The
reason subscribing is absent is in the module's own docs: bridging a
long-running Go consumer to a Lua callback needs `LState` serialisation, and
`LState` is not safe for concurrent use. See [[Lua bindings]].

## Failure modes

| Situation | Result |
|---|---|
| `Publish`/`Subscribe` after `Close` | `queue.ErrClosed` |
| Handler returns an error | Redelivery, unless the backend's `MaxRetries` is exceeded — then the message is dropped |
| Handler panics | Recovered, treated as an error |
| `Subscribe` with a nil handler | `queue/memory: nil handler` or `queue/sqlite: nil handler` |
| Queue closed while a message waits (memory) | The pending message is dropped |
| SQLite schema missing | Claim/publish errors from `database/sql` (`no such table: queue_messages`) |
| Consumer crashes mid-handler (SQLite) | The message reappears after `VisibilityTimeout` |

## Threading and ownership

- A `Queue` is safe for concurrent use. The provider binds one instance.
- One `Subscription` invokes its handler serially. Concurrency comes from
  competing subscriptions — in this process or across processes — or from a
  [[Pool]] around the handler body.
- `Handler` gets a context derived from the subscription's context; closing the
  subscription cancels it, and `Subscription.Close` then waits for the in-flight
  handler (bounded by the context you pass to `Close`). The SQLite backend derives
  its context from the one passed to `Subscribe`, so cancelling that stops the
  consumer. The memory backend derives from the queue's internal context instead:
  cancelling the `Subscribe` context does nothing there, and only
  `Subscription.Close` (or `Queue.Close`) stops the consumer.
- `Queue.Close` owns the subscriptions it created; the SQLite backend does not
  own the `*sql.DB` you hand it.

## Driver contract suite

`hex/queue/queuetest` is the shared contract suite every queue driver must
pass. Call `queuetest.Run` from a black-box test with a factory that returns a
fresh queue configured with short poll/retry delays and the requested
`maxRetries`:

```go
package myqueue_test

import (
	"testing"

	"github.com/jordanbrauer/hex/queue"
	"github.com/jordanbrauer/hex/queue/queuetest"
)

func TestMyQueue_satisfiesSharedContract(t *testing.T) {
	queuetest.Run(t, func(t *testing.T, maxRetries int) queue.Queue {
		q := myqueue.New(myqueue.Options{MaxRetries: maxRetries})

		t.Cleanup(func() { _ = q.Close(context.Background()) })

		return q
	})
}
```

The suite covers publish/subscribe round trips and message fields, per-topic
FIFO, competing consumers, delayed delivery, redelivery until max retries and
drop afterwards, handler panic recovery, `queue.ErrClosed` after `Close`,
`Subscription.Close` stopping delivery, and nil-handler errors.
`hex/queue/memory` and `hex/queue/sqlite` run it in their own tests.

## References

- GoDoc: [`hex/queue`](https://pkg.go.dev/github.com/jordanbrauer/hex/queue),
  [`hex/queue/memory`](https://pkg.go.dev/github.com/jordanbrauer/hex/queue/memory),
  [`hex/queue/sqlite`](https://pkg.go.dev/github.com/jordanbrauer/hex/queue/sqlite),
  [`hex/queue/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/queue/provider)
- ADR-0009 (`docs/adr/0009-queue-layered-model.md`) — generic Queue at the core,
  jobs on top, and why neither is sufficient alone.
- ADR-0010 (`docs/adr/0010-pool-wraps-pond.md`) — the deferred per-subscription
  concurrency knob.
- ADR-0004 (`docs/adr/0004-db-package-is-driver-agnostic.md`) — the "no driver
  imports in the core" pattern the provider follows.
- Tests: `queue/queuetest/queuetest.go`, `queue/memory/memory_test.go`,
  `queue/sqlite/sqlite_test.go`, `queue/provider/provider_test.go`,
  `hextest/queue_test.go`
- Related: [[Queue jobs]], [[Pool]], [[Database]], [[Lua bindings]],
  [[Events and queues]]
