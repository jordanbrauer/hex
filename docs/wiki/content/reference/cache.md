---
title: Cache
summary: "The byte-oriented Cache interface with TTL semantics, JSON-typed Get/Set/Remember helpers, the memory backend, the provider's config and Backend hook, and lazy expiry."
aliases: [cache, hex/cache, key-value, ttl, memory cache, hex/cache/memory, remember]
tags: [reference, cache]
verified_until: 2027-06-08
infobox:
  package: "`hex/cache`"
  provider: "`hex/cache/provider`"
  config: "`cache.*` ([[Configuration]])"
  related: "[[Providers]], [[Configuration]], [[Container]], [[Lua bindings]]"
---

# Cache

`hex/cache` is a driver-agnostic key-value cache with TTL semantics. The
`Cache` interface is byte-oriented so a backend never has to guess at your types;
the generic helpers `cache.Get`, `cache.Set`, and `cache.Remember` layer JSON
serialisation on top for the common case.

The package follows the same layering as [[Database]]: the core defines the
interface and imports no backend, and drivers live in subpackages
(`hex/cache/memory` today). Consumers resolve a cache by name from the
[[Container]] — `"cache"` by default — so swapping the backend is a
configuration change rather than a code change.

## When to use it

- For short-lived, derived, or expensive-to-recompute values: sessions, rendered
  fragments, upstream API responses, request counters.
- Through `hex/cache/provider` in a hex app, so the backend is chosen from
  config and bound as `"cache"`.
- With `memory.New()` or `memory.WithClock(...)` in tests that need a real cache
  without infrastructure, and deterministic expiry.
- Through a custom `Backend` hook when the app needs Redis, Valkey, memcached, or
  a shared cache in front of several processes.

Do not use it as durable storage: a cache entry can disappear at any time and
the memory driver loses everything on exit. Do not use it as a lock or a
single-flight primitive either — `Remember` explicitly does not deduplicate
concurrent callers.

## The mental model

```text
Cache interface (bytes in, bytes out)
  Get(key)        -> (value, hit, err)     miss is (nil, false, nil)
  Set(key, v, ttl)
  Delete(key)     deleting a missing key is fine
  Has(key)        -> (bool, err)
  Clear()         drivers may refuse
  Increment(key, delta) -> (int64, err)

cache.Get[T] / Set[T] / Remember[T]
  └── JSON encode on write, JSON decode on read

hex/cache/provider
  Register → Backend hook, else cache.driver → bind "cache" → install Lua module
  (no Boot, no Shutdown: a cache neither opens nor closes anything)
```

The TTL rule is the one thing to internalise:

| `ttl` | Meaning |
|---|---|
| `> 0` | The entry expires after that duration. |
| `0` | The entry never expires (for the cache's lifetime). |
| `< 0` | `cache.ErrNegativeTTL`; `Set` refuses it. |

A miss is not an error. The raw interface reports a miss with the `hit` bool;
`Get` does the same, and `Remember` reports a miss by calling its loader. For
`Get` and `Set`, `err != nil` means the backend or the encoding failed;
`Remember` also returns the loader's own error.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Cache` | `type Cache interface` | `Get`, `Set`, `Delete`, `Has`, `Clear`, `Increment`. Implementations must be safe for concurrent use. |
| `Get[T]` | `func Get[T any](ctx context.Context, c Cache, key string) (T, bool, error)` | JSON-decodes the stored bytes. `hit=false` with a zero value on a miss. |
| `Set[T]` | `func Set[T any](ctx context.Context, c Cache, key string, value T, ttl time.Duration) error` | JSON-encodes, then writes. Rejects a negative TTL. |
| `Remember[T]` | `func Remember[T any](ctx context.Context, c Cache, key string, ttl time.Duration, fn func(context.Context) (T, error)) (T, error)` | Returns the cached value, or calls `fn` and stores its result. |
| `ErrNegativeTTL` | `error` | Returned by `Set` (generic or driver) for `ttl < 0`. |
| `ErrMiss` | `error` | A sentinel for callers that want one; the helpers report a miss through the `hit` bool instead. |

`Remember` is a cache-aside read, not a lock:

- concurrent callers that all miss will all call `fn`, and the last write wins;
- if `fn` fails, nothing is stored and the error is returned;
- if the write fails, the value from `fn` is returned *together with* the cache
  error, so the caller decides whether a cache failure is fatal. This is the one
  place where a helper returns a usable value and a non-nil error.

Wrap `fn` in `golang.org/x/sync/singleflight` when duplicate work is the thing
you are trying to avoid.

`Increment` is the only atomic read-modify-write in the interface, and its rules
are worth knowing precisely:

- a missing key is created with the value `delta`, and the new entry has **no**
  expiration;
- a non-numeric existing value is an error;
- incrementing an expired entry starts from zero, and also drops the old TTL.

## The memory driver

`hex/cache/memory` is the backend shipped with the framework and the provider's
default.

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New() *Cache` | Empty cache using the wall clock. |
| `WithClock` | `func WithClock(now func() time.Time) *Cache` | Same, with an injectable clock for tests. Not an option — it is a constructor. |
| `Len` | `func (c *Cache) Len() int` | Diagnostics only: counts entries including expired-but-not-yet-swept ones. Not part of `Cache`. |

Semantics:

- **Expiry is lazy.** There is no background sweeper. An expired entry is noticed
  on the next `Get` (or `Has`, which is a `Get`) for that key and deleted then. An
  entry nobody reads again stays in the map, which is why `Len` can exceed the
  number of live entries and why a long-lived process should bound its key space
  itself.
- **No capacity limit and no eviction policy.** The memory driver never evicts a
  live entry to make room. `Delete` and `Clear` are the only ways to shrink it.
- **Values are copied on the way in and out**, so a caller mutating the slice it
  passed to `Set`, or the one `Get` returned, cannot corrupt the cache.
- **`Increment` is guarded by the same mutex as everything else**, so concurrent
  increments do not lose updates.
- **`Clear` empties the map** and returns `nil`; it is always safe here, unlike on
  a shared backend.

`WithClock` makes TTL tests deterministic without sleeping:

```go
now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
c := memory.WithClock(func() time.Time { return now })

_ = c.Set(context.Background(), "k", []byte("v"), time.Minute)
now = now.Add(2 * time.Minute) // the entry is now expired
```

## Provider

`hex/cache/provider` binds one `cache.Cache` into the container.

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"cache"` | Container name for the cache. |
| `Namespace` | `"cache"` | Config namespace consulted for `driver`. |
| `Backend` | `nil` | `func() cache.Cache`; when set, it wins and config is not consulted. |

```toml
# cache.toml contributed by hex/cache/provider
driver = "memory"
```

```cue
// cache.cue contributed by hex/cache/provider
driver?: "memory"
```

| Config key | Effect |
|---|---|
| `cache.driver` | `"memory"` (or unset) selects the memory backend. |

Backend selection is deliberately forgiving and deliberately narrow:

- an empty value or `"memory"` builds `memory.New()`;
- an **unrecognised** driver also builds `memory.New()` rather than failing to
  boot — but only when no schema validates the namespace, because the embedded
  `cache.cue` narrows `driver` to `"memory"` and rejects anything else at load
  time;
- a shared backend needs a `Backend` hook and your own schema contribution for
  that namespace, or the config never loads.

The provider reads config during `Register`, which means the config provider
must be registered before it. It exports `Configs()` for the embedded
`cache.toml`/`cache.cue` pair; add it to `config.Provider.Sources` before your
own config directory (see [[Configuration]]).

Lifecycle notes:

- **Nothing to close.** There is no `Shutdown` hook: the memory backend owns no
  resources beyond the map. A `Backend` hook that opens a connection is
  therefore your provider's responsibility, not this one's.
- **`Register` is where the backend is built**, so a `Backend` hook runs during
  the registration phase — do not do blocking I/O there. Return a lazily
  connecting client instead.
- **The Lua module is installed from `Register`** when a shared `hex/lua`
  environment is bound. See [[Lua bindings]] and [[REPL]]; the module is named
  `cache`.

A complete program using the interface, the typed helpers, and a deterministic
clock:

```go
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/cache/memory"
)

type user struct {
	Name  string
	Admin bool
}

func main() {
	ctx := context.Background()

	now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	c := memory.WithClock(func() time.Time { return now })

	if err := cache.Set(ctx, c, "user:1", user{Name: "Ada"}, time.Minute); err != nil {
		panic(err)
	}

	u, hit, err := cache.Get[user](ctx, c, "user:1")
	fmt.Printf("%+v hit=%t err=%v\n", u, hit, err)

	// Advance the clock past the TTL: the entry is gone and the miss is not
	// an error.
	now = now.Add(2 * time.Minute)

	u, hit, err = cache.Get[user](ctx, c, "user:1")
	fmt.Printf("%+v hit=%t err=%v\n", u, hit, err)

	// Remember fills the cache on a miss and reuses it afterwards.
	calls := 0
	load := func(context.Context) (user, error) {
		calls++

		return user{Name: "Grace"}, nil
	}

	for i := 0; i < 2; i++ {
		loaded, err := cache.Remember(ctx, c, "user:2", time.Minute, load)
		if err != nil {
			panic(err)
		}

		fmt.Printf("remember -> %s (loader calls: %d)\n", loaded.Name, calls)
	}

	visits, err := c.Increment(ctx, "visits", 3)
	if err != nil {
		panic(err)
	}

	fmt.Println("visits:", visits)
}
```

```text
{Name:Ada Admin:false} hit=true err=<nil>
{Name: Admin:false} hit=false err=<nil>
remember -> Grace (loader calls: 1)
remember -> Grace (loader calls: 1)
visits: 3
```

## Testing cache effects

`hextest.NewRecordingCache(t, base)` wraps a `cache.Cache` and records every
operation while delegating to the wrapped backend. A nil base uses a fresh
memory cache; pass `memory.WithClock(now)` when TTL expiry is under test:

```go
c := hextest.NewRecordingCache(t, nil)

// call the action or service with c
c.AssertPresent("user:1")
c.AssertMissing("user:2")
c.AssertOperation(hextest.CacheSet, "user:1")
c.AssertOperationCount(hextest.CacheGet, "user:1", 2)
```

Each `CacheOperation` records the kind (`CacheGet`, `CacheSet`, `CacheDelete`,
`CacheHas`, `CacheClear`, `CacheIncrement`), key, value bytes, TTL, hit flag,
increment delta/result, and error. `Operations()` and `OperationsFor(key)` return
copies in call order. `AssertPresent` returns the current value bytes and
`AssertMissing` checks absence; both inspect the wrapped cache without adding a
recorded operation. `AssertOperation` and `AssertOperationCount` return the
matching recorded operations. See [[App in tests]].

## Lua

The `cache` module exposes the same six operations with a `(value, err)` tuple
convention, strings only, and a TTL in seconds:

```lua
local cache = require("cache")

local ok, err = cache.set("greeting", "hi")         -- no TTL
local v, err = cache.get("greeting")                -- nil on a miss
local n, err = cache.increment("visits", 1)
```

Structured values must be JSON-encoded on the Lua side; the Go helpers'
transcoding does not apply across the binding. The module descriptor and its
generated Teal stub follow the conventions in [[Lua bindings]].

## Failure modes

| Situation | Result |
|---|---|
| `Get` on a missing or expired key | `(nil, false, nil)` — not an error |
| `cache.Get[T]` on a value that is not valid JSON for `T` | decode error, `hit=true` |
| `Set` with a negative TTL | `cache.ErrNegativeTTL` |
| `Increment` on a non-numeric value | driver error wrapping the parse failure |
| `Clear` on a backend that refuses | driver error (allowed by the interface) |
| Resolve `"cache"` before the provider ran | `container: binding "cache" not found` |

## Threading and ownership

- Every `Cache` implementation must be safe for concurrent use; the memory driver
  guards its map with a `sync.RWMutex`.
- The provider binds a singleton, so every consumer shares one backend. A second
  provider instance with a different `Binding` is how you get a second,
  independent cache.
- The cache owns its values: the memory driver copies on both sides of the
  boundary, so a caller's slice is never aliased by the stored entry.
- `context.Context` is accepted everywhere and carried through to a backend that
  talks to the network. The memory driver ignores it.

## Driver contract suite

`hex/cache/cachetest` is the shared contract suite every cache driver must
pass. Call `cachetest.Run` from a black-box test with a factory that returns a
fresh, empty `cache.Cache` per call and registers any cleanup:

```go
package mycache_test

import (
	"testing"

	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/cache/cachetest"
)

func TestMyCache_satisfiesSharedContract(t *testing.T) {
	cachetest.Run(t, func(t *testing.T) cache.Cache {
		c := mycache.New()

		t.Cleanup(c.Close)

		return c
	})
}
```

The suite covers set/get/has round trips, misses reported as `(nil, false,
nil)`, idempotent delete, `Clear` when the driver supports it, TTL expiry
(including `cache.ErrNegativeTTL`), `Increment` arithmetic and error cases, and
concurrent use. `hex/cache/memory` runs it in `cache/memory/memory_test.go`.

## References

- GoDoc: [`hex/cache`](https://pkg.go.dev/github.com/jordanbrauer/hex/cache),
  [`hex/cache/memory`](https://pkg.go.dev/github.com/jordanbrauer/hex/cache/memory),
  [`hex/cache/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/cache/provider)
- ADR-0005 (`docs/adr/0005-toml-config-with-yaml-env-map.md`) — the config
  layering the provider's `Configs()` participates in.
- ADR-0026 (`docs/adr/0026-lua-binding-descriptors.md`) — the module descriptor
  behind the `cache` Lua module.
- Tests: `cache/cachetest/cachetest.go`, `cache/memory/memory_test.go`,
  `cache/lua/lua_test.go`, `hextest/cache_test.go`
- Related: [[Configuration]], [[Providers]], [[Container]], [[Lua bindings]],
  [[Cache and disk]]
