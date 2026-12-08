---
title: Queue jobs
summary: "The typed job layer over any Queue: the Runner, Dispatch and Register, the JSON envelope, exponential backoff, MaxAttempts, dead-letter routing, and shutdown."
aliases: [jobs, hex/queue/jobs, job queue, queue job, jobs runner, runner, dispatch, dead letter, dead-letter, dlq, envelope]
tags: [reference, queue]
verified_until: 2027-06-08
infobox:
  package: "`hex/queue/jobs`"
  related: "[[Queue]], [[Pool]], [[Logging]], [[Providers]]"
---

# Queue jobs

`hex/queue/jobs` adds the Laravel/Sidekiq layer to [[Queue]]: named jobs, JSON
payloads, framework-owned retries with exponential backoff, and dead-letter
routing. It runs on any `queue.Queue`, so the transport stays swappable while the
retry policy stays consistent across every job in the app.

The split is ADR-0009's (`docs/adr/0009-queue-layered-model.md`): the queue moves
bytes, the job layer gives them meaning. A raw `Queue` handler that errors is
retried by the backend with a blunt cap; a `Runner` handler that errors is
retried with a schedule, a per-job attempt ceiling, and a place to send the
permanent failures.

## When to use it

- When work outlives a request and needs a payload: send an email, resize an
  image, sync a record.
- When a failed attempt should be retried later with growing delays rather than
  immediately.
- When permanently failing work needs to be kept for inspection instead of
  dropped.
- When two processes need to agree on the wire format — the envelope is plain
  JSON, so a dashboard or a dead-letter inspector can decode it without importing
  the package.

Do not use it when the consumer is in the same process and must not be retried or
delayed — that is the [[Queue]] interface directly. Do not use it as a scheduler;
a delayed dispatch is a one-shot delay, not a recurring trigger. Recurring work
is [[Scheduled jobs|hex/cron]].

## The mental model

```text
Dispatch(name, payload, opts)                  Start()
  ├── json.Marshal(payload)                      └── queue.Subscribe(Topic, dispatch)
  ├── build Envelope{name, payload, attempt:0}
  └── queue.Publish(Topic, envelopeJSON, Delay)  dispatch(msg)
                                                     ├── decode envelope
                                                     ├── attempt++
                                                     ├── look up handler by name
                                                     ├── run it (panic → error)
                                                     ├── success        → ack
                                                     ├── attempt < max  → republish with backoff
                                                     └── attempt >= max → dead-letter (or drop)
```

The envelope is the wire contract (this copy has already been retried once, hence
`attempt: 1`):

```json
{"name":"send-welcome","payload":{"email":"ada@example.com"},"attempt":1,"dispatched_at":"2026-12-08T12:00:00Z"}
```

`payload` is whatever JSON your handler registered for that name expects.
`max_attempts` is omitted unless a `DispatchOptions.MaxAttempts` override set it;
the consumer otherwise falls back to its runner's `Options.MaxAttempts`.
`Envelope.ID` is reserved and never populated by the runner; the message ID comes
from the queue, `Dispatch` returns it, and the dead-letter payload carries it as
`original_id`.
`attempt` counts dispatches of the job, not attempts of the underlying queue
delivery: a retry is a **new message** carrying `attempt+1`, published with a
delay. That is why an idempotent handler matters even more here — a crash after
the republish but before the queue acknowledges the original produces two
copies.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Envelope` | `type Envelope struct` | The exported wire format: `Name`, `Payload`, `Attempt`, `MaxAttempts`, `DispatchedAt`, plus a reserved, never-populated `ID`. |
| `Handler` | `func(ctx context.Context, payload json.RawMessage) error` | The raw payload is JSON; unmarshal it into your own struct. |
| `NewRunner` | `func NewRunner(q queue.Queue, opts Options) *Runner` | Applies defaults; does not subscribe. |
| `Register` | `func (r *Runner) Register(name string, handler Handler)` | One handler per name; registering twice replaces the handler. |
| `Dispatch` | `func (r *Runner) Dispatch(ctx context.Context, name string, payload any, opts ...DispatchOptions) (string, error)` | JSON-marshals the payload and publishes to the runner's topic. Returns the message ID. |
| `Start` | `func (r *Runner) Start(ctx context.Context) error` | Subscribes to the topic; returns immediately. |
| `Stop` | `func (r *Runner) Stop(ctx context.Context) error` | Closes the subscription and waits for the in-flight job. |
| `Options` | `type Options struct` | Runner defaults, below. |
| `DispatchOptions` | `type DispatchOptions struct` | Per-dispatch `Delay` and `MaxAttempts`. |

`Options`:

| Field | Default | Meaning |
|---|---|---|
| `Topic` | `"jobs"` | The single queue topic every job of this runner travels on. |
| `DeadLetterTopic` | `""` | Where exhausted and unrunnable jobs go. Empty means drop them. |
| `MaxAttempts` | `3` | Total attempts per job (initial try included). A negative value retries forever. |
| `BaseBackoff` | `1s` | First retry delay. Attempt *n* waits `BaseBackoff * 2^(n-1)`. |
| `MaxBackoff` | `5m` | Ceiling for the retry delay. |

`DispatchOptions`:

| Field | Meaning |
|---|---|
| `Delay` | Defer the first attempt for at least this long. |
| `MaxAttempts` | Override the runner's default for this job, when `> 0`. |

`Dispatch` rejects an empty name (`jobs: name is required`) and wraps a payload it
cannot marshal. Everything else about the job — the topic, the retry ceiling, the
dead-letter destination — comes from the runner.

## Retries, backoff, and the dead-letter topic

The retry decision lives in one place, and the order of checks is the contract:

| Situation | Outcome |
|---|---|
| Handler returns `nil` | Acknowledged. |
| Handler panics | Recovered; treated as an error (`job panic: …`). |
| Handler errors, `attempt < max` | Republished to the same topic with `attempt+1` and a backoff delay; the original is acknowledged. |
| Handler errors, `attempt >= max` | Dead-lettered (or dropped), then acknowledged. |
| Job name has no registered handler | Dead-lettered immediately — retrying cannot help. |
| Envelope is not valid JSON | Dead-lettered immediately — retrying cannot help. |
| Republish fails | The original handler returns the publish error, so the underlying queue redelivers the original message. |

The backoff is `BaseBackoff * 2^(attempt-1)`, capped at `MaxBackoff`. With the
defaults — 1 second base, 5 minute ceiling — the wait after attempt *n* is 1s, 2s,
4s, 8s and so on. The ceiling interacts with `MaxAttempts`: the check for
exhaustion happens before the backoff is computed, so with `MaxAttempts: 3` the
only waits are 1s and 2s, and the third attempt either succeeds or is
dead-lettered.

The delay is applied through `queue.PublishOptions.Delay`, so the backend must
support delayed delivery. Both shipped backends do, by polling: the memory
backend at `PollInterval` (default 50ms) and SQLite at `PollInterval` (default
200ms). A backoff shorter than the poll interval is rounded up to it in practice.

Dead letters are published to `DeadLetterTopic` as an envelope with two extra
fields (`original_id` and `error`); the rest of the envelope travels too, and
`max_attempts` appears only when a dispatch set it:

```json
{"name":"send-welcome","payload":{"email":"ada@example.com"},"attempt":3,"original_id":"m5","error":"smtp unavailable"}
```

Because `Envelope` is exported, an inspector can decode a dead-letter message
into a struct that embeds it:

```go
type deadLetter struct {
	jobs.Envelope
	OriginalID string `json:"original_id"`
	Error      string `json:"error"`
}
```

Behaviour at the edges, stated so you can rely on it:

- **Dead-lettering is best effort.** A failed publish to the dead-letter topic is
  logged, not propagated — the original message has already been acknowledged, so
  there is nothing left to retry.
- **`MaxAttempts: 0` on the runner means 3**, not "no attempts". Negative means
  retry forever, which the package documents as not recommended.
- **A per-dispatch `MaxAttempts` wins** over the runner default for that job, and
  it travels in the envelope, so the consumer enforces it.
- **Retries do not count queue-level deliveries.** The underlying backend's own
  `MaxRetries` and `VisibilityTimeout` still apply to each message it hands over;
  the job layer's ceiling is enforced on top of that.
- **Failures are logged through [[Logging|hex/log]]** at Warn for a retry or an
  unknown job name, and at Error for exhaustion, a decode failure, or a failed
  republish/dead-letter publish.

## Example: a retried job and a dead-lettered one

This program runs a runner over the memory backend. The first job fails once and
then succeeds; the second has no registered handler, so it goes to the
dead-letter topic immediately.

```go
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

// deadLetter decodes the payload the runner publishes to the dead-letter
// topic: a job envelope plus the original message ID and the failure.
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
	dead := make(chan deadLetter, 1)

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
		log.Fatal("dead-letter subscribe: ", err)
	}

	defer func() { _ = deadSub.Close(ctx) }()

	if err := runner.Start(ctx); err != nil {
		log.Fatal("start: ", err)
	}

	defer func() { _ = runner.Stop(ctx) }()

	if _, err := runner.Dispatch(ctx, "send-welcome", welcome{Email: "ada@example.com"}); err != nil {
		log.Fatal("dispatch: ", err)
	}

	select {
	case email := <-delivered:
		fmt.Printf("welcome delivered to %s after %d attempt(s)\n", email, attempts)
	case <-time.After(3 * time.Second):
		log.Fatal("job never succeeded")
	}

	// An unknown job name cannot be retried, so it goes straight to the
	// dead-letter topic instead of being lost.
	if _, err := runner.Dispatch(ctx, "no-such-job", nil); err != nil {
		log.Fatal("dispatch: ", err)
	}

	select {
	case dl := <-dead:
		fmt.Printf("dead-lettered %q: %s\n", dl.Name, dl.Error)
	case <-time.After(3 * time.Second):
		log.Fatal("job never dead-lettered")
	}
}
```

```text
2026/12/07 21:14:27 WARN jobs: retrying name=send-welcome attempt=1 next_in=50ms
welcome delivered to ada@example.com after 2 attempt(s)
2026/12/07 21:14:27 WARN jobs: unknown job name=no-such-job msg_id=m5
dead-lettered "no-such-job": unknown job "no-such-job"
```

The first and third lines are [[Logging|hex/log]] output on stderr; the delivered
and dead-lettered lines are the program's own.

## Lifecycle and concurrency

There is no provider for the job layer, and that is deliberate: a runner needs a
registered handler set before it starts and a `Stop` during shutdown, both of
which belong to the application. The usual shape is a provider of your own:

- build the `Runner` in `Register` (bind it so other providers can dispatch);
- `Register` every job name in the same phase — a dispatch that arrives before
  its handler is registered would be dead-lettered as unknown;
- `Start` in `Boot` and `Stop` in `Shutdown`, so the app's shutdown context bounds
  the wait for the in-flight job.

```go
// runnerProvider owns one job Runner: it binds it during Register, starts it
// during Boot, and stops it during Shutdown.
type runnerProvider struct {
	provider.Base

	runner *jobs.Runner
}

func (p *runnerProvider) Register(app provider.Application) error {
	q, err := container.Make[queue.Queue](app, "queue")
	if err != nil {
		return err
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

		if msg.Email == "" {
			return errors.New("missing email")
		}

		return nil
	})

	app.Singleton("jobs", func(*container.Container) (any, error) {
		return p.runner, nil
	})

	return nil
}

func (p *runnerProvider) Boot(ctx context.Context, app provider.Application) error {
	return p.runner.Start(ctx)
}

func (p *runnerProvider) Shutdown(ctx context.Context, app provider.Application) error {
	return p.runner.Stop(ctx)
}
```

Concurrency is one job at a time per runner. `Start` creates exactly one
subscription, and a subscription invokes its handler serially. To process more
than one job at once, either run several runners — competing consumers split the
topic between them, in one process or across hosts — or hand the job body to a
[[Pool]]. Do not call `Start` twice on one runner: the second call returns
`jobs: already started`.

`Stop` is safe to call on a runner that never started (it returns `nil`). After
`Stop`, a second `Start` is allowed and resubscribes.

## Failure modes

| Situation | Result |
|---|---|
| `Dispatch` with an empty name | `jobs: name is required` |
| Payload cannot be marshalled | `jobs: marshal payload for "<name>": …` |
| `Start` twice | `jobs: already started` |
| Job name never registered | Dead-lettered immediately (`unknown job "<name>"`) |
| Envelope not valid JSON | Dead-lettered immediately (`envelope decode: …`) |
| No `DeadLetterTopic` | The failing job is dropped instead of routed |
| Republish for a retry fails | The queue redelivers the original message |

## Threading and ownership

- A `Runner`'s handler map is a `sync.Map`; `Register` may be called while the
  runner is consuming, and the last write for a name wins.
- `Dispatch` is safe for concurrent use; it is a `queue.Publish` with an
  envelope, so throughput is the backend's.
- One runner handles one job at a time. Idempotent handlers plus competing
  runners are the scaling story.
- `Stop` waits for the in-flight handler up to the context you pass it; the queue's
  `Close` does the same for every subscription.

## References

- GoDoc:
  [`hex/queue/jobs`](https://pkg.go.dev/github.com/jordanbrauer/hex/queue/jobs),
  [`hex/queue`](https://pkg.go.dev/github.com/jordanbrauer/hex/queue)
- ADR-0009 (`docs/adr/0009-queue-layered-model.md`) — the Queue/Jobs split and
  the rejection of a queue-only or jobs-only design.
- ADR-0010 (`docs/adr/0010-pool-wraps-pond.md`) — why concurrency is the pool's
  job, not the subscription's, until a real pattern emerges.
- Tests: `queue/jobs/jobs_test.go`
- Related: [[Queue]], [[Pool]], [[Logging]], [[Providers]],
  [[Events and queues]]
