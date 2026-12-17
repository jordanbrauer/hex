---
title: HTTP client
summary: "The outbound http.Client wrapper: options and defaults, retry and backoff rules, body replay, per-attempt timeouts, result semantics, logging, and the Underlying escape hatch."
aliases: [httpx, hex/httpx, http client, outbound http, retries, backoff, retryable status, client]
tags: [reference, http]
verified_until: 2027-06-08
infobox:
  package: "`hex/httpx`"
  related: "[[HTTP server]], [[Logging]], [[Configuration]], [[Model]]"
---

# HTTP client

`hex/httpx` is an outbound HTTP client for hex apps. It wraps `*http.Client`
with retries (through `hex/retry`), a per-attempt timeout, structured
request/response logging through `hex/log`, and a default `User-Agent`. The
surface is small on purpose: `New`, `Do`, and the `Get`/`Post` conveniences.

`hex/httpx` is the **outbound HTTP client**. It is not the `httpx` struct tag:
model fields use `httpx:"name"` / `httpx:"-"` to declare their HTTP/JSON/OpenAPI
surface names and visibility, and custom model action inputs use location
prefixes such as `httpx:"query:name"`. Model tags are never read by this client;
see [[Model]] for the tag contract.

The wrapper is not a service mesh. There is no circuit breaker, no rate limiter,
no request deduplication, and no request-ID injection. When you need something
it does not expose, reach the wrapped client with `Underlying()`.

## When to use it

- A handler or job calls an external API and wants retries on transient
  failures without writing the loop.
- Several call sites should share one timeout and `User-Agent` policy.
- You want every outbound call logged with status, attempt count, and latency.

Do not use it for inbound server behaviour — that is [[HTTP server|hex/web]].
Do not assume it makes a call idempotent: retries replay the request, including
non-idempotent methods (see the warning below).

## The mental model

A `Client` holds normalised `Options`, one `*http.Client`, and a set of
retryable status codes:

```text
httpx.New(Options)
  ├── normalise defaults (timeout, attempts, backoff, retry-on set)
  ├── build http.Client{Transport, Timeout}
  └── keep the retry-on codes as a set

Do(ctx, req)
  ├── attach ctx, default headers, replayable body
  ├── retry.Do(attempt loop)
  │     ├── attempt: c.http.Do(req)
  │     ├── transport error        → retry
  │     ├── status in RetryOn      → drain, close, retry
  │     └── any other status       → return the response
  └── return the final response (or the terminal error)
```

Two distinctions matter:

1. **A retryable status that runs out of attempts is not an error.** `Do`
   returns the last `*http.Response` (still 503, say) with a `nil` error. Check
   the status yourself.
2. **A transport error that runs out of attempts is an error.** `Do` returns
   `nil` for the response and the last error.

The retry decision is made inside `retry.Do`, which also honours the context
between attempts and during the backoff sleep.

## Options

`New` treats the zero value of every field as "use the default".

| Field | Type | Default | Meaning |
|---|---|---|---|
| `Timeout` | `time.Duration` | `30s` | Applied to **each attempt** via `http.Client.Timeout`, not to the whole call. |
| `MaxAttempts` | `int` | `3` | Total attempts, initial plus retries. `1` disables retries. |
| `BaseBackoff` | `time.Duration` | `200ms` | Delay before the second attempt; doubles per attempt. |
| `MaxBackoff` | `time.Duration` | `30s` | Cap on an individual delay. |
| `RetryOn` | `[]int` | `{429, 500, 502, 503, 504}` | Status codes that trigger a retry. |
| `UserAgent` | `string` | `""` | Set on every request whose `User-Agent` is empty. |
| `Transport` | `http.RoundTripper` | `http.DefaultTransport` | Underlying transport. |

`RetryOn` replaces the default set rather than adding to it: pass all the codes
you want. An empty slice means the defaults.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(opts Options) *Client` | Normalises defaults and builds the wrapped client. Never returns an error. |
| `Do` | `func (c *Client) Do(ctx context.Context, req *http.Request) (*http.Response, error)` | The retrying call. Works on a shallow copy with `ctx` attached; mutates the shared header map and consumes the body reader. |
| `Get` | `func (c *Client) Get(ctx context.Context, url string) (*http.Response, error)` | Convenience for a body-less GET. |
| `Post` | `func (c *Client) Post(ctx context.Context, url, contentType string, body io.Reader) (*http.Response, error)` | Convenience POST; sets `Content-Type` when `contentType` is non-empty. |
| `Underlying` | `func (c *Client) Underlying() *http.Client` | The wrapped client. Bypasses retry, logging, and default headers. |
| `Options` | `type Options struct` | The table above. |
| `Client` | `type Client struct` | Safe for concurrent use. |

There is no constructor error to check and no `Close`: the underlying
`*http.Client` keeps its transport's connection pool, which lives for the
process. A client is a long-lived value — build it in a provider's `Register` or
`Boot` and share it, rather than creating one per request.

## Retry rules

An attempt is retried when either:

- `c.http.Do` returns an error (DNS, connection reset, timeout, TLS failure,
  context deadline from the per-attempt timeout); or
- the response status is in `RetryOn`.

Everything else returns immediately — a 400, a 404, and a 200 are all final on
the first attempt. Redirects are followed by the wrapped `http.Client` before
the wrapper sees a status, unless you change `CheckRedirect` through
`Underlying()`. The response body of a retried attempt is drained
and closed before the next attempt, so the connection returns to the pool.

The delay before attempt `n+1` is `BaseBackoff × 2^(n-1)`, capped at
`MaxBackoff`. `hex/retry` supports jitter, but `hex/httpx` does not set any, so
the schedule is deterministic:

```text
attempt 1 → fail → wait 200ms   (defaults)
attempt 2 → fail → wait 400ms
attempt 3 → return the last result
```

`Retry-After` is **not** parsed, and the retry decision does **not** consider
the HTTP method. Both are worth repeating:

> [!WARNING]
> Retries are not restricted to idempotent methods. A `POST` that returns 503 is
> sent again, body and all. If replaying a request is unsafe, use `MaxAttempts: 1`
> for that call site (or a separate `Client`) and handle the retry yourself.

The per-attempt `Timeout` also bounds the total: a call can take up to
`MaxAttempts × Timeout` plus the backoff delays. Size the caller's context
deadline with that in mind; the context cancels the loop between attempts and
during sleeps.

## Error types

There is no hex-specific error type to inspect. Failures surface as the standard
library's values:

| Failure | Error value |
|---|---|
| Transport failure (DNS, reset, TLS, per-attempt timeout) | `*url.Error` wrapping the underlying network error. |
| Caller context cancelled or expired | `context.Canceled` or `context.DeadlineExceeded` (from `retry.Do`). |
| Request construction fails in `Get`/`Post` | The `http.NewRequestWithContext` error. |
| Retryable status exhausts attempts | No error; the failing `*http.Response` is returned. |

The internal sentinel that drives the retry loop is unexported and never
reaches the caller. Use `errors.Is`/`errors.As` on the returned error, and check
`resp.StatusCode` for the status case.

## Body replay

`Do` needs the request body to be readable once per attempt:

- If `req.Body` is nil, nothing to do.
- If `req.GetBody` is already set — which `http.NewRequest` does for
  `*bytes.Buffer`, `*bytes.Reader`, and `*strings.Reader` — each retry reopens
  the body through it.
- Otherwise `Do` reads the whole body into memory once, replaces it with a
  replayable reader, and sets `GetBody` and `ContentLength`.

That last case has a cost and a limitation: an arbitrarily large or unbounded
stream (a file upload, an SSE-like request body) is buffered in full before the
first attempt. For a streaming upload, bypass the wrapper with
`Underlying().Do` or supply a `GetBody` yourself.

`Do` attaches the context to a shallow copy, but the copy shares the header map
with your request — a default `User-Agent` is visible there — and it reads (and
replaces) the body on the copy, which consumes the reader you supplied. Do not
reuse the request for a second call, and do not read it concurrently.

## Logging

Every attempt logs through `hex/log` (see [[Logging]] for the output contract):

| Outcome | Level | Fields |
|---|---|---|
| Transport error on an attempt | Warn | `method`, `url`, `attempt`, `error`, `latency` |
| Retryable status on an attempt | Warn | `method`, `url`, `status`, `attempt`, `latency` |
| Call returns a response | Info | `method`, `url`, `status`, `attempts`, `total_latency` |

A call that ends on a transport error logs a Warn for the last attempt and
returns; no Info line is written. The client always calls the logger — whether a
line appears is the [[Logging|hex/log]] level's decision — so a test that asserts
on stdout should raise the level with `log.SetLevel(log.ErrorLevel)`.

## Escape hatch

`Underlying()` returns the wrapped `*http.Client`. Use it when you need:

- `CheckRedirect`, `Jar`, or a transport-level tweak;
- a streaming upload the retry loop would buffer;
- a call that must not be retried or logged.

Bypassing `Client.Do` also bypasses retries, the default `User-Agent`, and the
log lines. That is the point of the hatch — and the reason to use it sparingly.

## Example

This program points the client at a server that fails twice with 503 and then
succeeds. The retry log is raised to Error so the printed output stays
deterministic:

```go
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"time"

	"github.com/jordanbrauer/hex/httpx"
	hexlog "github.com/jordanbrauer/hex/log"
)

func main() {
	hexlog.SetLevel(hexlog.ErrorLevel) // quiet the retry log for this example

	var attempts atomic.Int32

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		_, _ = fmt.Fprintln(w, "ok")
	}))
	defer upstream.Close()

	c := httpx.New(httpx.Options{
		Timeout:     2 * time.Second,
		MaxAttempts: 3,
		BaseBackoff: 10 * time.Millisecond,
	})

	resp, err := c.Get(context.Background(), upstream.URL)
	if err != nil {
		panic(err)
	}

	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("status=%d attempts=%d body=%q\n", resp.StatusCode, attempts.Load(), body)
}
```

```text
status=200 attempts=3 body="ok\n"
```

The exhausted case looks different: point the same client at a server that
always returns 503 and `Do` returns `resp.StatusCode == 503` with a `nil` error
after three attempts. A server that is not listening at all returns a `nil`
response and a non-nil error.

## Failure modes

| Situation | Result |
|---|---|
| All attempts hit a retryable status | The last `*http.Response` (still failing) and a `nil` error. |
| All attempts hit a transport error | `nil` response and the last error. |
| Non-retryable status (400, 404, 200, …) | Returned on the first attempt with a `nil` error. |
| Context cancelled before or between attempts | `nil` response and the context error. |
| Per-attempt timeout expires | That attempt's transport error; retried until attempts or the caller's deadline run out. |
| `MaxAttempts: 1` | Exactly one attempt, no retries. |
| Request body cannot be read | `Do` returns the read error before any attempt. |
| Request body is a large stream and `GetBody` is nil | The whole body is buffered in memory; avoid for uploads. |
| `Get`/`Post` with an invalid URL | The `http.NewRequestWithContext` error, before any attempt. |
| `Underlying().Do` used directly | No retries, no default `User-Agent`, no httpx log lines. |

## Threading and ownership

- A `Client` is safe for concurrent use. Its fields are set in `New` and never
  written afterwards; the wrapped `http.Client` and its transport handle
  concurrency.
- `Do` mutates the `*http.Request` it is given. One request, one call.
- The caller owns the returned response and must drain and close its body.
  `Do` closes the bodies of intermediate responses it discards.
- The wrapped transport's idle connections outlive calls. Call
  `Underlying().CloseIdleConnections()` at shutdown if the process needs a clean
  close.
- Logging goes through the process-wide `hex/log` handler; the client holds no
  logger instance. See [[Logging]].

## References

- GoDoc: [`hex/httpx`](https://pkg.go.dev/github.com/jordanbrauer/hex/httpx),
  [`hex/retry`](https://pkg.go.dev/github.com/jordanbrauer/hex/retry)
- Upstream: [net/http Client](https://pkg.go.dev/net/http#Client)
- Tests: `httpx/httpx_test.go`, `retry/retry_test.go`
- Related: [[HTTP server]], [[Logging]], [[Configuration]], [[Retry]]
