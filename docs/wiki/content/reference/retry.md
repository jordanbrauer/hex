---
title: Retry
summary: "Exponential backoff with Do and Backoff: option defaults, error classification with ErrPermanent and IsRetryable, jitter, context cancellation, and the failure modes that bite."
aliases: [hex/retry, exponential backoff, retry policy, jitter, retryable, permanent error, errpermanent]
tags: [reference, reliability]
verified_until: 2027-06-08
infobox:
  package: "`hex/retry`"
  related: "[[HTTP client]], [[Queue jobs]], [[Telemetry]]"
---

# Retry

`hex/retry` is a small, generic exponential-backoff helper. `retry.Do` calls a
function up to a bounded number of times, sleeping between failed attempts, and
stops early when the context ends or the error is classified as permanent.
`retry.Backoff` exposes the same delay calculation for callers that want to log
or display a schedule.

The package has no HTTP, database, or queue knowledge. `hex/httpx` builds its
HTTP retry loop on it; application code can use it for any operation that is
safe to repeat. That last condition is the important one — see the pitfalls
below.

## When to use it

- An operation can fail transiently and is safe to repeat: an idempotent
  upstream call, a lock acquisition, a best-effort write with a natural key.
- You want bounded retries with exponential growth and an optional jitter,
  without pulling in a workflow engine.
- You want one classification point for “retry this” versus “fail now”:
  `retry.ErrPermanent` wrapped into the error, or an `IsRetryable` predicate.

Do not use it to hide a persistently failing dependency, to retry a
non-idempotent side effect, or as a substitute for a durable queue's delivery
and dead-letter handling ([[Queue jobs]]). Retries happen in-process and are
lost when the process exits.

## The mental model

```text
retry.Do(ctx, fn, Options)

  for attempt = 1 … MaxAttempts:
    ctx already done?        → return ctx.Err()
    err = fn(ctx)
    nil?                     → return nil
    err wraps ErrPermanent?  → return err
    IsRetryable(err) == false? → return err
    last attempt?            → return err
    sleep Backoff(attempt, Options)   (ctx can cancel the sleep)
```

Three invariants fall out of that loop:

1. `MaxAttempts` counts the **first call too**. `MaxAttempts: 3` means one
   initial attempt plus two retries, not three retries.
2. A delay is taken **after** a failed attempt, never after the final one.
   `Backoff(1, opts)` is therefore the delay before the second call, and
   `Backoff` is 1-indexed.
3. Context cancellation is checked before each attempt and while a backoff sleep
   is pending. When that check fires, `Do` returns `ctx.Err()` and discards the
   operation error. The check does not run after the final attempt, and a
   terminal result (`ErrPermanent` or an `IsRetryable` veto) is returned before
   any sleep — those errors win instead.

## Options

`Do` and `Backoff` normalise a zero-valued `Options` before use. Every field is
optional.

| Field | Type | Default | Meaning |
|---|---|---|---|
| `MaxAttempts` | `int` | `3` | Total attempts, including the first. |
| `BaseDelay` | `time.Duration` | `200ms` | Delay before the second attempt. |
| `MaxDelay` | `time.Duration` | `30s` | Cap on any single delay. |
| `Multiplier` | `float64` | `2` | Exponential base: delay = `BaseDelay × Multiplier^(attempt-1)`, capped by `MaxDelay`. |
| `Jitter` | `float64` | `0` (off) | Symmetric randomisation in `±(delay × Jitter)`, clamped to `[0, …]`. Values above `1` are clamped to `1`; zero or negative disables jitter. |
| `IsRetryable` | `func(error) bool` | `nil` | Return `false` to stop immediately. `nil` means retry every non-nil error. |

The zero value of `Options` is a usable retry: three total attempts with
200 ms and 400 ms sleeps between them. A fourth attempt would follow an 800 ms
sleep; all of these are below the 30 s cap. Set `MaxDelay` explicitly when the
growing delays would exceed your request budget.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Options` | `type Options struct` | The table above. |
| `ErrPermanent` | `var ErrPermanent = errors.New("retry: permanent")` | Wrap it with `%w` to mark an error terminal. |
| `Do` | `func Do(ctx context.Context, fn func(context.Context) error, opts Options) error` | Runs the loop; returns `nil` on success, the last error on exhaustion, or a context error. |
| `Backoff` | `func Backoff(attempt int, opts Options) time.Duration` | The delay after the given 1-indexed attempt. Normalises `opts` the same way `Do` does. |

`Backoff` is useful for observability: log “will retry in `Backoff(attempt,
opts)`” before sleeping, or assert a schedule in a test without running the
sleeps. `Do` itself logs nothing and emits no metrics.

## Error classification

By default every non-nil error is retryable. Two mechanisms narrow that:

**Wrap `ErrPermanent`** when the error is final:

```go
if resp.StatusCode == http.StatusBadRequest {
	return fmt.Errorf("create order: %w: %w", retry.ErrPermanent, err)
}
```

`Do` checks `errors.Is(err, ErrPermanent)` after the attempt and returns the
error unchanged when it matches. Wrapping preserves the original error, so
callers can still match it with `errors.Is`.

**Pass `IsRetryable`** when the decision belongs to the caller:

```go
opts := retry.Options{
	IsRetryable: func(err error) bool {
		var netErr net.Error
		return errors.As(err, &netErr) && netErr.Timeout()
	},
}
```

Order matters: `ErrPermanent` is checked **before** `IsRetryable`. A permanent
error stops even if the predicate would have allowed a retry. When
`IsRetryable` returns `false`, `Do` returns that attempt's error immediately —
it does not wrap it or replace it.

## Context and timeouts

`Do` does not impose a per-attempt timeout. The function receives the context
and is responsible for using it:

```go
err := retry.Do(ctx, func(ctx context.Context) error {
	attemptCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	return callUpstream(attemptCtx)
}, retry.Options{MaxAttempts: 4})
```

- If `ctx` is already cancelled when `Do` starts, `fn` is never called and
  `Do` returns `ctx.Err()`.
- If `ctx` ends during a backoff sleep, `Do` returns `ctx.Err()` immediately;
  the delay does not finish.
- If `ctx` ends while `fn` is running, `Do` cannot interrupt `fn`; it only sees
  the cancellation after `fn` returns. `fn` must respect the context itself.
- A context error from the pre-attempt check or the backoff select wins over the
  last error from `fn`. On the final attempt, or when a terminal error stops the
  loop, `Do` returns that operation error instead — capture it yourself if the
  distinction matters.

## Pitfalls

| Pitfall | What happens |
|---|---|
| `MaxAttempts` is negative | The loop body never runs and `Do` returns `nil` without calling `fn`. Always pass a positive count (or leave it zero for the default). |
| Retrying a non-idempotent operation | The side effect can happen more than once. Use an idempotency key, or retry only the read/transaction that is safe. |
| `IsRetryable` too broad | Retries 400s, validation failures, and permanent business errors until the attempts run out. Classify at the source. |
| No per-attempt timeout | A hung call consumes the whole budget and ignores the backoff schedule. Bound each attempt. |
| `MaxDelay` left at zero | It becomes 30 s, not “no cap”. Set a value that fits the caller's deadline. |
| Expecting the last error after cancellation | A pending-backoff cancellation returns `ctx.Err()` instead; on the final attempt or a terminal error, the operation error is returned. Capture it yourself if the distinction matters. |
| Nesting retries | `hex/httpx` already retries; wrapping it in another `retry.Do` multiplies attempts. Pick one layer. |

Jitter is off by default. Turn it on when many callers retry the same dependency
at the same time — for example `Jitter: 0.2` spreads a thundering herd over a
20% window around each delay. Jitter is applied after the `MaxDelay` cap, so a
jittered delay can exceed `MaxDelay` by the jitter fraction; the cap bounds the
base delay, not the random result.

## Threading

`Do` is stateless; it can be called concurrently from as many goroutines as you
like. `fn` runs serially within one `Do` call, on the calling goroutine. If the
same `Options.IsRetryable` closure is shared across concurrent calls, it must be
safe for concurrent use. Sleeps use the standard timer; there are no background
workers, no goroutines, and nothing to shut down.

## Example

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/retry"
)

func main() {
	attempts := 0

	err := retry.Do(context.Background(), func(context.Context) error {
		attempts++
		if attempts < 3 {
			return errors.New("temporary upstream failure")
		}
		return nil
	}, retry.Options{
		MaxAttempts: 4,
		BaseDelay:   time.Millisecond,
		MaxDelay:    5 * time.Millisecond,
	})

	fmt.Printf("flaky: attempts=%d err=%v\n", attempts, err)

	attempts = 0

	err = retry.Do(context.Background(), func(context.Context) error {
		attempts++
		return fmt.Errorf("card declined: %w", retry.ErrPermanent)
	}, retry.Options{MaxAttempts: 5, BaseDelay: time.Millisecond})

	fmt.Printf("permanent: attempts=%d err=%v\n", attempts, err)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()

	attempts = 0

	err = retry.Do(ctx, func(context.Context) error {
		attempts++
		return errors.New("still failing")
	}, retry.Options{MaxAttempts: 10, BaseDelay: 200 * time.Millisecond})

	fmt.Printf("cancelled: attempts=%d deadline=%v err=%v\n",
		attempts, errors.Is(err, context.DeadlineExceeded), err)

	for attempt := 1; attempt <= 4; attempt++ {
		fmt.Printf("backoff(%d)=%v\n", attempt, retry.Backoff(attempt, retry.Options{
			BaseDelay: 100 * time.Millisecond,
			MaxDelay:  250 * time.Millisecond,
		}))
	}
}
```

```text
flaky: attempts=3 err=<nil>
permanent: attempts=1 err=card declined: retry: permanent
cancelled: attempts=1 deadline=true err=context deadline exceeded
backoff(1)=100ms
backoff(2)=200ms
backoff(3)=250ms
backoff(4)=250ms
```

The flaky call succeeds on its third attempt; the permanent error short-circuits
after one; the cancelled call stops during the first backoff and reports the
deadline instead of `still failing`. The schedule doubles until `MaxDelay` caps
it, then stays there.

## References

- GoDoc: [`hex/retry`](https://pkg.go.dev/github.com/jordanbrauer/hex/retry)
- Tests: `retry/retry_test.go`
- Related: [[HTTP client]] (its own retry loop built on this package),
  [[Queue jobs]] (durable delivery and dead-letter handling), [[Telemetry]]
  (recording attempt counts and delays)
