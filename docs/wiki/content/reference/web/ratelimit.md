---
title: Rate-limit middleware
summary: "Generic Echo v5 route middleware backed by hex/ratelimit: client-IP default keying, custom key functions, 429 problem responses with Retry-After, configuration errors, and per-process limits."
aliases: [web/ratelimit, hex/web/ratelimit, webratelimit, rate limit middleware, rate-limit middleware, HTTP rate limiting]
tags: [reference, http, reliability]
verified_until: 2027-06-18
infobox:
  package: "`hex/web/ratelimit`"
  requires: "`hex/ratelimit`"
  related: "[[Rate limiting]], [[HTTP server]], [[Errors]]"
---

# Rate-limit middleware

`hex/web/ratelimit` is the generic Echo v5 route middleware over
[[Rate limiting|hex/ratelimit]]. It maps a `*ratelimit.KeyedLimiter` policy to
incoming requests: each request derives a key, checks the per-key token bucket,
and either continues to the handler or fails closed with a 429.

The package owns no buckets or global state. You construct the limiter and
pass it in `Options`; each `Middleware` consults only the limiter you gave it.
The middleware imports Echo v5, `hex/errors`, and `hex/ratelimit` only, so it
works on a bare `*echo.Echo` as well as a `hex/web.Server`.

## When to use it

- To throttle per-client HTTP traffic on a route, group, or globally.
- To give an endpoint its own budget without hand-writing the Echo closure.
- To return canonical `rate_limited` responses from a `hex/web` server while
  still emitting a `Retry-After` hint for well-behaved clients.

Do not use it as a distributed limiter: each process keeps its own buckets, so
`N` replicas admit up to `N ×` the configured rate. Use a gateway or shared
store for a fleet-wide quota. For login throttling inside a session guard, use
the guard's built-in `hex/ratelimit` throttle instead; this package is for
route middleware.

## Wiring

Mount the middleware on the route or group it should protect:

```go
limiter := ratelimit.NewKeyed(10, 20, 10_000)

mw, err := webratelimit.New(webratelimit.Options{Limiter: limiter})
if err != nil {
	return err
}

srv.Echo().GET("/api/items", listItems, mw.Handler())
srv.Echo().Group("/api").Use(mw.Handler())
```

Imports are `github.com/jordanbrauer/hex/ratelimit` and
`github.com/jordanbrauer/hex/web/ratelimit` (package name `webratelimit`). In a
`hex/web/provider` app, build the middleware inside the provider's `Configure`
hook so it runs after the built-in stack:

```go
Configure: func(server *web.Server) error {
	mw, err := webratelimit.New(webratelimit.Options{
		Limiter: ratelimit.NewKeyed(10, 20, 10_000),
	})
	if err != nil {
		return err
	}

	server.Echo().Use(mw.Handler())

	return nil
},
```

A limiter instance passed to `New` may be shared across middleware values as
long as the key functions produce disjoint namespaces; otherwise use a separate
`KeyedLimiter` per policy.

## Keying

`Options.Key` derives the bucket key from the request. Nil uses `KeyByIP`, which
returns `c.RealIP()` — the socket peer unless the Echo instance has an
`IPExtractor`:

```go
mw, err := webratelimit.New(webratelimit.Options{
	Limiter: ratelimit.NewKeyed(10, 20, 10_000),
	Key: webratelimit.KeyByIP, // the default
})
```

Behind a trusted proxy, configure `Echo().IPExtractor` with
`echo.ExtractIPFromXFFHeader` or `echo.ExtractIPFromRealIPHeader` and explicit
trust options. Without an extractor every client collapses into the proxy's
bucket; with an extractor an untrusted client can spoof forwarding headers if
the trust range is wrong. For authenticated traffic, key by a stable identity
such as the user or tenant ID instead of an IP.

`Key` is an ordinary `func(c *echo.Context) string`:

```go
mw, err := webratelimit.New(webratelimit.Options{
	Limiter: ratelimit.NewKeyed(30, 60, 10_000),
	Key: func(c *echo.Context) string {
		return c.RealIP() + ":" + c.Request().Method + ":" + c.Path()
	},
})
```

Returning the same string makes requests share a bucket; different strings use
independent buckets. An empty string is a valid literal key, so return a
non-empty key for every request whose traffic should be isolated. `c.Path()` is
the matched route pattern, so a global middleware with a route/method key gives
each endpoint its own budget. Separate `Middleware` values with separate
limiters are independent; there is no hidden process-global limiter.

## Response behavior

The middleware calls `KeyedLimiter.Allow(key)` synchronously. Allowed requests
continue to the next handler.

When the bucket is empty the middleware does not call the next handler. It sets
`Retry-After` when the limiter can produce a reservation delay and returns
`ErrRateLimited` (`echo.ErrTooManyRequests`, HTTP 429):

| Surface | Rejection behavior |
|---|---|
| `hex/web.Server` | Canonical `rate_limited` problem+json (`status: 429`, `kind: rate_limited`, `code: rate_limited`) through the shared error boundary. |
| Bare `*echo.Echo` | Echo's standard 429 response via `echo.ErrTooManyRequests`. |

`Retry-After` is whole seconds, rounded up and at least `1`. The middleware
computes it by reserving a token for the same key and immediately cancelling the
reservation, so the header read does not consume a token or extend the wait.
When the limiter cannot admit a reservation at all (a finite rate with burst
`0`), the rejection still returns 429 but omits `Retry-After`. The middleware
does not emit `X-RateLimit-*` headers because `KeyedLimiter` exposes no
per-key limit or reset API; build those counters at your edge if a client needs
them. Rejections never reveal whether a key exists or how close it is to its
limit.

## Failure modes

| Situation | Behavior |
|---|---|
| `Options.Limiter` is nil | `New` returns `ErrInvalidConfig` (`web.ratelimit.invalid_config`) with field `limiter`. The middleware is never installed in a broken state. |
| Over the limit | Fails closed: 429 is returned and the next handler does not run. |
| Unlimited limiter (`rps <= 0`) | Fails open: every request is admitted. |
| Limiter with burst `0` and finite rate | Every request is rejected with 429 (no `Retry-After`, since no reservation can succeed). |
| Key evicted by `maxKeys` | The next request for that key starts with a fresh burst; see [[Rate limiting]] for the memory/leakage tradeoff. |
| Multiple processes | Each process limits independently; the effective fleet rate is `processes × rps`. |
| Middleware not attached to a route | That route is not limited. |

There are no background goroutines, timers, or shutdown hooks. The limiter is
safe for concurrent use; the middleware itself is immutable after `New`.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Options` | `type Options struct` | `Limiter *ratelimit.KeyedLimiter` (required) and `Key KeyFunc` (nil uses `KeyByIP`). |
| `KeyFunc` | `type KeyFunc func(c *echo.Context) string` | Derives the bucket key; same key shares a bucket. |
| `KeyByIP` | `func KeyByIP(c *echo.Context) string` | Default key: `c.RealIP()`. |
| `Middleware` | `type Middleware struct` | Immutable Echo middleware value. |
| `New` | `func New(opts Options) (*Middleware, error)` | Validates options; nil limiter returns `ErrInvalidConfig`. |
| `Middleware.Options` | `func (m *Middleware) Options() Options` | Returns a copy of the normalized options. |
| `Middleware.Handler` | `func (m *Middleware) Handler() echo.MiddlewareFunc` | The Echo middleware function. |
| `ErrRateLimited` | `var ErrRateLimited = echo.ErrTooManyRequests` | 429 rejection returned when a request exhausts its bucket. |
| `ErrInvalidConfig` | `var ErrInvalidConfig = errors.Invalid(...)` | Invalid middleware configuration (`web.ratelimit.invalid_config`). |

## Example

```go
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/ratelimit"
	"github.com/jordanbrauer/hex/web/ratelimit"
)

func main() {
	mw, err := webratelimit.New(webratelimit.Options{
		Limiter: ratelimit.NewKeyed(1, 1, 100),
	})
	if err != nil {
		panic(err)
	}

	e := echo.New()
	e.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	}, mw.Handler())

	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.10:4000"

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		fmt.Printf("request %d -> %d Retry-After=%q\n", i, rec.Code, rec.Header().Get(echo.HeaderRetryAfter))
	}
}
```

```text
request 1 -> 200 Retry-After=""
request 2 -> 429 Retry-After="1"
```

## References

- GoDoc: [`hex/web/ratelimit`](https://pkg.go.dev/github.com/jordanbrauer/hex/web/ratelimit)
- Underlying limiter: [[Rate limiting]] (`hex/ratelimit`)
- Tests: `web/ratelimit/ratelimit_test.go`,
  `web/ratelimit/architecture_test.go`, `examples/parity/http_test.go`
  (end-to-end 429 burst)
- Related: [[HTTP server]], [[Rate limiting]], [[Errors]]
