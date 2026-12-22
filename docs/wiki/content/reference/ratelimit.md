---
title: Rate limiting
summary: "The x/time/rate token-bucket wrapper: New and NewFromInterval, Allow/Wait/Reserve, per-key limiters with bounded eviction, keying, and HTTP middleware in hex/web/ratelimit."
aliases: [ratelimit, hex/ratelimit, hex/web/ratelimit, rate limit, rate limiting, rate limiter, throttling, token bucket, keyed limiter, burst]
tags: [reference, reliability]
verified_until: 2027-06-08
infobox:
  package: "`hex/ratelimit`"
  related: "[[HTTP server]], [[Pool]], [[Logging]]"
---

# Rate limiting

`hex/ratelimit` is a thin wrapper around
[`golang.org/x/time/rate`](https://pkg.go.dev/golang.org/x/time/rate). A
`Limiter` is the upstream token bucket: it admits events up to a sustained rate
with a burst allowance. `KeyedLimiter` keeps one bucket per string key — per
user, per IP, per tenant — and bounds how many keys it tracks.

The wrapper does not introduce a new algorithm or a new decision model. It adds
constructors with hex-friendly units and a keyed limiter; everything else is the
upstream API through a type alias.

## When to use it

- To cap outbound calls to a dependency that publishes a quota: an upstream API,
  a database, a mail provider.
- To throttle per-client traffic in an HTTP middleware, keyed by an
  authenticated user ID or a trusted client address.
- To keep a background worker or [[Pool]] from flooding a resource.
- To get a delay hint without blocking, via `Reserve`.

Do not use it as a distributed limiter. Each process has its own buckets, so
`N` replicas admit up to `N ×` the configured rate. A shared quota needs a
shared store (Redis, a gateway, or the dependency's own limiter). Do not use it
as a queue: `Wait` blocks the caller, it does not schedule work.

## The mental model

```text
New(rps, burst)              → token bucket: refills at rps, holds at most burst
NewFromInterval(d, burst)    → the same bucket, refilling one token every d

Allow()      → consume a token now? (true / false, never blocks)
Wait(ctx)    → block until a token is available, or ctx ends
Reserve()    → reserve a token and return a delay hint; caller waits/cancels
```

A fresh bucket starts full, so the first `burst` calls succeed immediately.
After that, tokens arrive at the configured rate. That is why `New(1, 3)`
allows three immediate calls and rejects the fourth, then admits roughly one
per second.

The keyed layer is the same bucket per key:

```text
NewKeyed(rps, burst, maxKeys)
  └── limiterFor(key)
        existing key → touch, return its bucket
        new key      → evict least-recently-touched if at maxKeys, then create
```

`Allow`, `Wait`, and `Reserve` on `KeyedLimiter` take the key as an argument
(`Wait` takes the context first), and every key gets the same rate and burst. To
apply different limits to different classes of traffic, build separate limiters.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Limiter` | `type Limiter = rate.Limiter` | The upstream token bucket. `Allow`, `AllowN`, `Wait`, `WaitN`, `Reserve`, `ReserveN`, `SetLimit`, `SetBurst`, `Limit`, `Burst` are all available. |
| `New` | `func New(rps float64, burst int) *Limiter` | `rps <= 0` means unlimited (`rate.Inf`). `burst` is the bucket size. |
| `NewFromInterval` | `func NewFromInterval(d time.Duration, burst int) *Limiter` | One event every `d`. `d <= 0` means unlimited. |
| `KeyedLimiter` | `type KeyedLimiter struct` | One limiter per string key, bounded by `maxKeys`. |
| `NewKeyed` | `func NewKeyed(rps float64, burst, maxKeys int) *KeyedLimiter` | `rps` and `burst` apply to every key. `maxKeys <= 0` means unbounded. |
| `KeyedLimiter.Allow` | `func (k *KeyedLimiter) Allow(key string) bool` | Consume a token for `key` if available. |
| `KeyedLimiter.Wait` | `func (k *KeyedLimiter) Wait(ctx context.Context, key string) error` | Block until `key` has a token or `ctx` ends. |
| `KeyedLimiter.Reserve` | `func (k *KeyedLimiter) Reserve(key string) *rate.Reservation` | Reserve for `key`; use `Delay()` / `Cancel()`. |
| `KeyedLimiter.Tokens` | `func (k *KeyedLimiter) Tokens(key string) float64` | Current available tokens for `key` without consuming one (non-destructive admission checks such as failure-only login throttles). |
| `KeyedLimiter.Len` | `func (k *KeyedLimiter) Len() int` | Number of tracked keys. |

The zero value of `KeyedLimiter` is not usable — its internal map is nil, so
`Allow`, `Wait`, and `Reserve` panic on first use (`Len` still returns 0).
Construct it with `NewKeyed`. A zero `rate.Limiter` is usable but admits nothing
useful; use `New`.

## Rates, bursts, and units

| Argument | Value | Effect |
|---|---|---|
| `rps` | `> 0` | Sustained events per second. `10` means ten per second. |
| `rps` | `0` or negative | Unlimited. Every `Allow` succeeds and `Wait` returns immediately, even when `burst` is 0. |
| `burst` | `>= 1` | Maximum tokens held; also the number of immediate calls after idle. |
| `burst` | `0` | With a finite rate (`rps > 0`), nothing is ever admitted: `Allow` returns false and `Wait` returns `rate: Wait(n=1) exceeds limiter's burst 0` immediately. An unlimited rate wins and admits everything. |
| `NewFromInterval` `d` | `> 0` | One token every `d` (for example `50 * time.Millisecond` = 20/s). |
| `NewFromInterval` `d` | `0` or negative | Unlimited. |

`rps` is a `float64`, so fractional rates work: `New(0.5, 1)` admits one event
every two seconds. The burst is independent of the rate — a large burst lets a
client spend a quiet period's allowance at once.

## Allowing, waiting, and reserving

`Allow` is the non-blocking decision. It is the right call in a request path
where an over-limit request should get a 429 immediately:

```go
if !limiter.Allow() {
	return echo.ErrTooManyRequests
}

callUpstream()
```

`Wait` blocks until a token is available. It is the right call for a background
worker that should proceed eventually:

```go
if err := limiter.Wait(ctx); err != nil {
	return fmt.Errorf("wait for quota: %w", err)
}
```

`Wait` returns the context error when the caller cancels. When the context has a
deadline that is too near for the required delay, it returns
`rate: Wait(n=1) would exceed context deadline` instead; when the requested
number of tokens exceeds the burst, it returns the burst error immediately.
Give it a deadline; without one, a low rate can block for as long as the caller
is willing to wait.

`Reserve` is the middle path: it reserves the token and returns a
`*rate.Reservation` without sleeping:

```go
r := limiter.Reserve()
if !r.OK() {
	return errors.New("request exceeds the bucket's burst")
}

time.Sleep(r.Delay())
callUpstream()
```

Call `r.Cancel()` if the caller decides not to use the reservation; that returns
the reserved tokens. A reservation that is neither used nor cancelled keeps the
tokens reserved until the reservation's time passes.

## Keyed limiting

```go
perUser := ratelimit.NewKeyed(10, 20, 10_000)

if !perUser.Allow("user:" + userID) {
	return echo.ErrTooManyRequests
}
```

Every distinct key starts with its own full burst. That is what makes per-client
limits feel fair, and it is also why the key space needs a bound: an attacker
who can choose keys can otherwise grow the map without limit. `maxKeys` caps it.
When a new key arrives at capacity, the least-recently-touched key is dropped.
The eviction is a linear scan of the key map, not a strict LRU, and it only runs
on the insert path.

Dropping a key also drops its bucket. A client whose key was evicted comes back
to a fresh burst, so the cap trades strict memory bounds for a small amount of
rate-limit leakage. Keep `maxKeys` large enough for the real working set, and
key by something stable and bounded — an authenticated user or tenant ID — when
you can.

The keyed limiter is safe for concurrent use. Its mutex covers the map lookup
and insert; the per-key buckets are themselves safe for concurrent use.

## HTTP integration

`hex/ratelimit` stays transport-free; generic Echo v5 route middleware lives in
`hex/web/ratelimit` (package `webratelimit`). Build a `KeyedLimiter`, pass it to
the middleware, and mount the handler on the route or group you want to limit:

```go
import (
	"github.com/jordanbrauer/hex/ratelimit"
	"github.com/jordanbrauer/hex/web/ratelimit"
)

perIP := ratelimit.NewKeyed(10, 20, 10_000)

mw, err := webratelimit.New(webratelimit.Options{Limiter: perIP})
if err != nil {
	return err
}

srv.Echo().Use(mw.Handler())
```

The middleware defaults to keying on `c.RealIP()` (`KeyByIP`) and returns
Echo's standard 429 error, which `hex/web` renders as canonical `rate_limited`
problem+json with a `Retry-After` header. Customize `Options.Key` for
authenticated users, tenants, or route/method-scoped budgets. See
[[Rate-limit middleware]] for the full keying, response, and failure contract.

`c.RealIP()` is the socket peer unless the Echo instance has an `IPExtractor`.
Behind a trusted proxy, set `Echo().IPExtractor` to
`echo.ExtractIPFromXFFHeader` (or `ExtractIPFromRealIPHeader`) with explicit
trust options. Without an extractor, every request keys on the proxy address and
collapses into one bucket; with one, an untrusted client can spoof the header
unless the trust range is correct. For authenticated traffic, key by the user or
tenant ID instead.

The middleware sets `Retry-After` from a cancelled `Reserve` reservation, rounded
up to whole seconds. It does not emit `X-RateLimit-*` headers because
`KeyedLimiter` does not expose a per-key limit or reset API. Do not leak whether
the key exists or how close it is to the limit.

## Failure modes and threading

| Situation | Result |
|---|---|
| Over the limit with `Allow` | `false`, no error. The caller chooses 429, a drop, or a fallback. |
| Over the limit with `Wait` | Blocks until a token is available; returns `ctx.Err()` when cancelled, or `rate: Wait(n=…) would exceed context deadline` when the deadline is too near. |
| `burst` is 0 | With a finite rate, `Allow` is always false and `Wait` fails immediately with the burst error. `rps <= 0` overrides this and admits everything. |
| `rps` is 0 or negative | Unlimited; no waiting and no rejections. |
| Key evicted | The next request for that key gets a fresh bucket and a full burst. |
| `Reserve` ignored | The tokens stay reserved until the reservation's time passes; call `Cancel` to return them. |
| Multiple processes | Each process limits independently; the effective fleet rate is `processes × rps`. |
| Zero-value `KeyedLimiter` | `Allow`, `Wait`, and `Reserve` panic on first use (nil map); `Len` returns 0. Use `NewKeyed`. |
| Eviction under high cardinality | Each insert at capacity scans every tracked key; keep `maxKeys` bounded and the key space coarse. |

The limiter owns no goroutines or background timers. `Wait` blocks the calling
goroutine with a timer bounded by its context, and `Reserve` returns a value;
there is nothing to shut down.
The package emits no logs or metrics — record `Len()` or a counter around the
decision if you need visibility, and see [[Telemetry]] for the meter surface.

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
	lim := ratelimit.New(1, 3)

	for i := 1; i <= 4; i++ {
		fmt.Printf("allow %d: %v\n", i, lim.Allow())
	}

	keyed := ratelimit.NewKeyed(1, 1, 2)

	fmt.Println("alice:", keyed.Allow("alice"))
	fmt.Println("alice again:", keyed.Allow("alice"))
	fmt.Println("bob:", keyed.Allow("bob"))
	fmt.Println("keys:", keyed.Len())

	mw, err := webratelimit.New(webratelimit.Options{
		Limiter: ratelimit.NewKeyed(1, 2, 1000),
	})
	if err != nil {
		panic(err)
	}

	e := echo.New()
	e.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	}, mw.Handler())

	for i := 1; i <= 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.9:4242"
		e.ServeHTTP(rec, req)
		fmt.Printf("request %d -> %d %q\n", i, rec.Code, rec.Body.String())
	}
}
```

```text
allow 1: true
allow 2: true
allow 3: true
allow 4: false
alice: true
alice again: false
bob: true
keys: 2
request 1 -> 200 "ok"
request 2 -> 200 "ok"
request 3 -> 429 ""
```

The first limiter spends its burst of three and rejects the fourth call. Alice
and Bob have independent buckets, so Alice's second call is rejected while Bob's
first succeeds; two keys are tracked. The HTTP middleware admits the burst of
two and returns 429 on the third request from the same address.

## References

- GoDoc: [`hex/ratelimit`](https://pkg.go.dev/github.com/jordanbrauer/hex/ratelimit)
- Upstream: [`golang.org/x/time/rate`](https://pkg.go.dev/golang.org/x/time/rate)
- Tests: `ratelimit/ratelimit_test.go`
- Guide: [[Deploy, observe and secure a hex app]] — middleware placement, key
  choice, and trusted-proxy IP extraction.
- Middleware: [[Rate-limit middleware]] (`hex/web/ratelimit`)
- Related: [[HTTP server]], [[Pool]], [[Logging]], [[Telemetry]]
