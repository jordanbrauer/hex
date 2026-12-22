---
title: App in tests
summary: "hextest boots real apps and isolated SQLite databases, and provides side-effect test doubles for events, queues, caches, and disk: NewApp, NewSQLiteDB, NewEventRecorder, NewRecordingQueue, NewRecordingCache, and NewDisk."
aliases: [hextest, hex/hextest, test app, test bootstrap, app in tests, boot an app in a test, sqlite test database, database test harness, event recorder, recording queue, recording cache, temp disk]
tags: [reference, testing]
verified_until: 2027-06-08
infobox:
  package: "`hex/hextest`"
  related: "[[App]], [[Providers]], [[Web testing]], [[Environments]]"
---

# App in tests

`hex/hextest` has two lifecycle entry points and four side-effect helpers.
`NewApp` builds a real [[App]] for a test — environment pinned to Test, every
provider you pass registered, `Bootstrap` run, and `Shutdown` scheduled through
`t.Cleanup` — so a test exercises the app's actual wiring ([[Container]]
bindings, config, providers, routes) instead of a hand-assembled stand-in.
`NewSQLiteDB` opens an isolated SQLite database in `t.TempDir()`, applies the
app's raw SQL migrations, runs an optional seed callback, and closes and deletes
the database through `t.Cleanup`. `examples/parity/` uses `NewApp` and
`NewEventRecorder` to boot and assert the canonical typical-app fixture.

For typical action and service tests, the side-effect helpers assert what the
code did without external infrastructure: `NewEventRecorder` captures named
events and payload args from an `*events.Bus`, `NewRecordingQueue` records
published messages and options, `NewRecordingCache` wraps any `cache.Cache` and
logs operations while asserting present/missing state, and `NewDisk` opens a
temporary local disk with filesystem assertions. They install no production
globals and are safe for concurrent use; cleanup that they own runs through
`t.Cleanup`.

## When to use it

- An acceptance or integration test needs the real provider stack — the
  [[Web testing|webtest client]], a migrated database, a configured cache.
- A provider's `Register`/`Boot` interaction is under test.
- A test needs `config`/`container.Make` to behave exactly as in `main`.
- A repository or seeder test needs a migrated, optionally seeded SQLite
  database with no external service — use `NewSQLiteDB`.
- An action or service test needs to assert emitted events, queued messages,
  cache operations/state, or filesystem effects without a broker, Redis, or a
  real storage service — use the recording helpers and `NewDisk`.

Do not boot an App to unit-test a function that takes its dependencies as
parameters; construct the value directly. Do not use it to test the CLI binary;
a compiled `hex` is exercised through its command tree, not through an App.

## What it does

`hextest.NewApp(t, providers...)` performs the same four steps a `main` does,
with the test as owner:

```text
hex.New(hex.WithEnvironment(env.Test))
  ├── Register(providers...)              queues providers, no I/O
  ├── Bootstrap(context.Background())     provider Register, then Boot
  └── t.Cleanup(Shutdown)                 reverse provider order, after the test
```

- `Register` only appends to the registry; the provider's own `Register` runs
  inside `Bootstrap`, in the order given. Provider order matters exactly as it
  does in production — config first, then providers that read it.
- A failure in register or bootstrap calls `t.Fatalf` with a `hextest: …`
  message, so the test stops where the wiring failed.
- `Shutdown` runs in `t.Cleanup` with a fresh `context.Background()`; an error
  there is reported with `t.Errorf` and does not stop the test's cleanup chain.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `NewApp` | `func NewApp(t *testing.T, providers ...provider.Service) *hex.App` | Boots the App; returns it for `Container()`, `Make`, `Events()`, and the rest of `hex.App`. |
| `NewSQLiteDB` | `func NewSQLiteDB(t *testing.T, opts SQLiteOptions) *sql.DB` | Opens a temp-dir SQLite database, migrates it, optionally seeds it, and schedules close + directory removal via `t.Cleanup`. |
| `SQLiteOptions` | `type SQLiteOptions struct` | `Migrations fs.FS` (required), `MigrationsDir string`, `Seed SeedFunc`. |
| `SeedFunc` | `func(context.Context, *sql.DB) error` | Optional post-migration seed callback; invoke the app's own seeder/factory here. |
| `NewEventRecorder` | `func NewEventRecorder(t testing.TB, bus *events.Bus, names ...string) *EventRecorder` | Subscribes to each distinct named event, records emissions with payload args, and unsubscribes via `t.Cleanup`. |
| `EventRecord`, `EventRecorder` | structs | One captured emission (`Name`, `Args`) and the recorder (`Records`, `All`, `Count`, `AssertEmitted`, `AssertNotEmitted`, `AssertEmittedCount`). |
| `NewRecordingQueue` | `func NewRecordingQueue(t testing.TB) *RecordingQueue` | A `queue.Queue` test double that captures publishes and closes via `t.Cleanup`. |
| `PublishedMessage`, `RecordingQueue` | structs | Captured `ID`, `Topic`, `Body`, `Options` and the queue (`Messages`, `MessagesFor`, `AssertPublished`, `AssertPublishedCount`). |
| `NewRecordingCache` | `func NewRecordingCache(t testing.TB, base cache.Cache) *RecordingCache` | Wraps `base` (nil means a fresh memory cache), records every operation, and asserts state/ops. |
| `CacheOp`, `CacheOperation`, `RecordingCache` | types | Operation kind constants, captured operation fields, and the wrapper (`Operations`, `OperationsFor`, `AssertPresent`, `AssertMissing`, `AssertOperation`, `AssertOperationCount`). |
| `NewDisk` | `func NewDisk(t testing.TB) *TempDisk` | A `hex/disk/local` disk rooted in `t.TempDir()` with filesystem assertions. |
| `TempDisk` | `type TempDisk struct{ *local.Local; … }` | Embeds the local disk and adds `AssertExists`, `AssertMissing`, `AssertContents`, `AssertDirectory`. |

`NewApp` has no option bag. Its signature pins three decisions on purpose:

| Decision | Value | Why |
|---|---|---|
| Environment | `env.Test` | Config's env overlay (`.env.test`) and any `IsTest` branch see the test environment. |
| Context | `context.Background()` | No per-test deadline on boot or shutdown. Use a manual assembly when a test needs a timeout. |
| Owner | `*testing.T` | `t.Fatalf`, `t.Helper`, and `t.Cleanup` are the lifecycle. |

`NewApp` takes `*testing.T`, not `testing.TB`. It cannot be used from a
benchmark or from a helper declared against `testing.TB`, and it must be called
on the test goroutine — `t.Fatalf` from another goroutine is a test bug. The
side-effect helpers accept `testing.TB`, and their assertion methods report via
`t.Errorf` with a `hextest: <seam>: …` prefix.

## Supplying the provider list

`NewApp` accepts the same `[]provider.Service` the app's `Boot` function
registers. Two patterns keep that list in one place.

**A `Providers()` helper beside `Boot`.** The scaffold's `app/boot.go` lists
providers inline; extracting them lets `main` and tests share one list. `hex
init` does not generate this helper, so add it when the test needs it:

```go
// app/boot.go
package app

import (
	"github.com/jordanbrauer/hex"
	hexprovider "github.com/jordanbrauer/hex/provider"

	"example.com/yourapp/app/provider"
)

// Providers returns the providers Boot registers, so tests can boot the same
// wiring without duplicating the list.
func Providers() []hexprovider.Service {
	return []hexprovider.Service{
		provider.Config(),
		provider.Database(),
		provider.Web(),
	}
}

func Boot(kernel *hex.App) error {
	return kernel.Register(Providers()...)
}
```

The alias is forced: the app's provider subpackage and `hex/provider` are both
named `provider`. The app's own constructors keep the plain `provider` name;
only the framework's `Service` type needs the alias.

```go
kernel := hextest.NewApp(t, app.Providers()...)
```

**Manual assembly** when the test needs a custom context, a different
environment, or a boot order the helper cannot express. `examples/swapi/main_test.go`
uses the same Boot → Bootstrap → `t.Cleanup(Shutdown)` shape; the snippet below
pins Test explicitly, while swapi leaves the environment to `env.Detect`:

```go
kernel := hex.New(hex.WithEnvironment(env.Test))

if err := app.Boot(kernel); err != nil {
	t.Fatalf("boot: %v", err)
}

ctx := context.Background()

if err := kernel.Bootstrap(ctx); err != nil {
	t.Fatalf("bootstrap: %v", err)
}

t.Cleanup(func() { _ = kernel.Shutdown(ctx) })
```

Do not mix the two: `NewApp` already bootstraps, so calling `Bootstrap` on its
result is a no-op, and registering providers after `Bootstrap` returns
`hex: cannot Register providers after Bootstrap`.

## Throwaway SQLite database

`NewSQLiteDB` is the database half of the harness for typical app tests. It
opens a fresh file under `t.TempDir()` with a single-connection pool, applies
the app's raw SQL migrations through `hex/db/sqlite.Migrate`, runs `Seed` when
provided, and closes the connection in `t.Cleanup`; the temp directory is
removed after the connection closes.

| Option | Type | Notes |
|---|---|---|
| `Migrations` | `fs.FS` | Required. The app's raw SQL migrations, normally an embedded `database.Migrations`. Any `fs.FS` works; `//go:embed` fixtures satisfy it. |
| `MigrationsDir` | `string` | Directory inside `Migrations` holding the paired `*.up.sql` / `*.down.sql` files. Empty means the FS root, matching `sqlite.Migrate`. |
| `Seed` | `SeedFunc` | Optional `func(context.Context, *sql.DB) error` run after migrations on the same connection. Nil leaves the migrated schema empty. |

Seeders and factories stay app-owned per decision-36 (`database/seeders`,
`database/factories`); `Seed` is ordinary Go that constructs the app's
repository over the connection and calls its seeder. No framework runtime
seeder package is involved:

```go
conn := hextest.NewSQLiteDB(t, hextest.SQLiteOptions{
	Migrations:    database.Migrations,
	MigrationsDir: database.MigrationsDir,
	Seed: func(ctx context.Context, conn *sql.DB) error {
		repo, err := sqlite.NewWidgetRepository(conn)
		if err != nil {
			return err
		}

		return (seeders.DatabaseSeeder{}).Run(ctx, seeders.Deps{Widgets: repo})
	},
})
```

`NewSQLiteDB` does not boot an App, read config, or set any package-level
default. Each call owns its directory, DSN, and connection pool, so separate
calls are isolated and safe from parallel tests. Use it directly for repository,
seeder, and parity-fixture tests; pass `NewApp` providers when the test also
needs the full app wiring.

## Events: record named emissions

`NewEventRecorder(t, bus, names...)` subscribes to each distinct name through
the bus's normal `On` path, so it never replaces the bus or stops existing
subscribers. It records the event name and a copy of the payload argument slice
in emission order, and removes its subscriptions in `t.Cleanup`:

```go
rec := hextest.NewEventRecorder(t, app.Events(), "order.paid", "order.refunded")

if err := service.Paid(ctx, "ord-1"); err != nil {
	t.Fatalf("Paid: %v", err)
}

paid := rec.AssertEmitted("order.paid")
if got := paid[0].Args[0]; got != "ord-1" {
	t.Errorf("order.paid order = %v, want ord-1", got)
}

rec.AssertEmittedCount("order.paid", 1)
rec.AssertNotEmitted("order.refunded")
```

- Only watched names are captured; the bus has no wildcard subscription. Use
  `Records(name)` for one name, `All()` for global order, and `Count(name)` for a
  raw count.
- `Args` values are not deep-copied, matching the bus; treat mutable payloads as
  read-only.
- `AssertEmitted` fails with the emitted event names in the message and returns
  the captured records; `AssertEmittedCount` and `AssertNotEmitted` include the
  observed counts in their failure messages.

## Queue: record published messages

`NewRecordingQueue(t)` is a `queue.Queue` test double that records each
`Publish` call as a `PublishedMessage{ID, Topic, Body, Options}` and returns
deterministic IDs (`m1`, `m2`, …). Bodies and option metadata are copied, so
mutating the caller's slices or maps after `Publish` does not change the
record. `Close` is scheduled in `t.Cleanup` and also accepts an earlier call:

```go
q := hextest.NewRecordingQueue(t)
runner := jobs.NewRunner(q, jobs.Options{Topic: "jobs"})

if _, err := runner.Dispatch(ctx, "send-receipt", Receipt{OrderID: "ord-1"}); err != nil {
	t.Fatalf("Dispatch: %v", err)
}

messages := q.AssertPublished("jobs")
if messages[0].ID != "m1" || messages[0].Topic != "jobs" {
	t.Errorf("published = %+v, want m1 on jobs", messages[0])
}

var env jobs.Envelope
if err := json.Unmarshal(messages[0].Body, &env); err != nil {
	t.Fatalf("decode envelope: %v", err)
}
```

- `Messages()` returns all captured messages, `MessagesFor(topic)` filters by
  topic, `AssertPublished(topic)` fails when none were published, and
  `AssertPublishedCount(topic, n)` fails on a mismatch.
- Only the first `PublishOptions` value is captured, matching the memory backend.
  `Options` carries `Delay`, `DedupKey`, and `Metadata` for assertions.
- `Subscribe` accepts handlers for wiring compatibility but the recording queue
  never delivers messages. Use `hex/queue/memory` when a test needs consumption,
  retries, or competing consumers.

## Cache: record operations and assert state

`NewRecordingCache(t, base)` wraps any `cache.Cache` and delegates every method
to it while appending a `CacheOperation` to the log. Passing a nil base uses a
fresh `hex/cache/memory` cache; pass `memory.WithClock(...)` when TTL behaviour
matters:

```go
c := hextest.NewRecordingCache(t, nil)

if err := service.Read(ctx, "notes/today.txt"); err != nil {
	t.Fatalf("Read: %v", err)
}

c.AssertPresent("file:notes/today.txt")
c.AssertMissing("file:notes/missing.txt")
c.AssertOperation(hextest.CacheSet, "file:notes/today.txt")
c.AssertOperationCount(hextest.CacheGet, "file:notes/today.txt", 2)

for _, op := range c.OperationsFor("file:notes/today.txt") {
	_ = op // Op, Key, Value, TTL, Delta, Hit, Result, Err
}
```

- `Operations()` and `OperationsFor(key)` return defensive copies in call order.
  Each record carries the kind (`CacheGet`, `CacheSet`, `CacheDelete`,
  `CacheHas`, `CacheClear`, `CacheIncrement`) plus the relevant value, TTL, hit
  flag, delta, result, and any error.
- `AssertPresent(key)` fails when the key is missing and returns its bytes;
  `AssertMissing(key)` fails when it is present. State assertions read the
  wrapped cache directly and do not add an operation to the log.
- `AssertOperation(op, key)` and `AssertOperationCount(op, key, n)` assert on the
  recorded operation log and return the matching operations.

## Disk: assert filesystem effects

`NewDisk(t)` returns a `*TempDisk`: a `hex/disk/local` disk rooted in a fresh
`t.TempDir()`, removed through `t.Cleanup`. It embeds `*local.Local`, so it
satisfies `disk.Disk` directly and adds assertions for the common effects:

```go
d := hextest.NewDisk(t)

if err := service.Upload(ctx, d, "uploads/report.txt", []byte("data")); err != nil {
	t.Fatalf("Upload: %v", err)
}

d.AssertExists("uploads/report.txt")
d.AssertContents("uploads/report.txt", []byte("data"))
d.AssertDirectory("uploads")
d.AssertMissing("uploads/old.txt")
```

- `AssertExists` accepts files and directories; `AssertMissing` fails when either
  exists; `AssertContents` compares exact bytes and reports a read error for a
  missing file or directory; `AssertDirectory` requires an existing directory.
- Assertions report through `t.Errorf` with a `hextest: disk: …` prefix, include
  the path, and are safe on a nil receiver. Each `NewDisk` owns its root, so
  parallel subtests do not share files.

## Example

```go
package app_test

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/provider"
)

// spy records which lifecycle hooks ran.
type spy struct {
	provider.Base
	registered bool
	shutdown   bool
	seenEnv    env.Environment
}

func (p *spy) Register(app provider.Application) error {
	p.registered = true
	p.seenEnv = app.Environment()

	return nil
}

func (p *spy) Shutdown(context.Context, provider.Application) error {
	p.shutdown = true

	return nil
}

func TestBoot(t *testing.T) {
	s := &spy{}

	t.Run("booted", func(t *testing.T) {
		kernel := hextest.NewApp(t, s)

		if !s.registered {
			t.Fatal("provider did not register")
		}

		if s.seenEnv != env.Test {
			t.Fatalf("provider saw %v, want Test", s.seenEnv)
		}

		if kernel.Environment() != env.Test {
			t.Fatalf("app environment = %v, want Test", kernel.Environment())
		}
	})

	// The subtest ending ran NewApp's t.Cleanup, which shut the App down.
	if !s.shutdown {
		t.Fatal("provider did not shut down")
	}
}
```

## Isolation and cleanup

- **A fresh App and Container** per call. Bindings, event subscribers, and
  provider state do not leak between tests that each call `NewApp`.
- **A fresh SQLite file and connection** per `NewSQLiteDB` call. Each call
  creates its own `t.TempDir()` database with `MaxOpenConns: 1`, applies
  migrations and `Seed` before returning, then closes the connection and removes
  the directory in LIFO `t.Cleanup` order — deterministic even in parallel
  tests, and no production global or config is touched.
- **Cleanup is LIFO.** `t.Cleanup` runs in reverse registration order, so
  anything you registered before `NewApp` is torn down *after* the App shut down;
  anything registered after it runs *before*. Do not assume the App outlives a
  handle created after it.
- **The config default is process-wide.** The config provider installs its
  `*Store` as a package-level default (`config.SetDefault`), and the last App to
  boot wins. Providers resolve the store from their own Container, but code that
  calls the package-level `config.Get` helpers reads whichever App booted most
  recently. Keep App-booting tests sequential, or avoid the package helpers in
  parallel tests.
- **The environment is Test, not "a test config".** Config's per-environment
  file is the `.env.<environment>` overlay (`.env.test`), which wins over the
  base `.env`. Per-namespace TOML is not environment-selected: a test that needs
  different TOML layers a separate `Sources` entry or a `UserDir` in its config
  provider.
- **The web provider starts its listener.** `hex/web/provider`'s `Boot` calls
  `Server.Start`, so booting the full provider list opens the configured
  address. `webtest` does not use that listener (it wraps `Echo()` in an
  `httptest` server), so point the test configuration at `:0` when the address
  is yours to choose, or run such tests serially.
- **Shutdown is best-effort.** `NewApp` reports a shutdown error with
  `t.Errorf`; a test that must prove a clean shutdown should call
  `kernel.Shutdown` itself and assert the error.

## Failure modes

| Situation | Result |
|---|---|
| A provider's `Register` fails | `t.Fatalf("hextest: register: …")`; no App is returned. |
| A provider's `Boot` fails | `t.Fatalf("hextest: bootstrap: …")`; no App-level `Shutdown` is scheduled. The provider registry rolls back the providers that did boot, so only the failing provider's own pre-error work is left behind. |
| `Shutdown` fails | `t.Errorf("hextest: shutdown: …")` during cleanup. |
| `NewSQLiteDB` missing `Migrations` | `t.Fatalf("hextest: sqlite: SQLiteOptions.Migrations is required")`. |
| SQLite open fails | `t.Fatalf("hextest: sqlite open: …")`; no connection to close. |
| SQLite migrate fails | `t.Fatalf("hextest: sqlite migrate: …")`; cleanup still closes the connection and removes the temp directory. |
| `Seed` returns an error | `t.Fatalf("hextest: sqlite seed: …")`; cleanup still runs. |
| SQLite close fails | `t.Errorf("hextest: sqlite close: …")` during cleanup. |
| Two providers bind the same name | The later binding replaces the earlier one, as in production; the earlier provider is silently shadowed. |
| `NewApp` is called after a previous App booted | A second App exists; both see their own Container, but the package-level config default now points at the new one. |
| A test calls `t.Parallel()` around `NewApp` | The Apps boot concurrently and compete for process-wide defaults (last boot wins). Prefer serial boot, or isolate the globals explicitly. `NewSQLiteDB`, `NewDisk`, and the recording helpers have no such restriction. |
| `NewEventRecorder` receives a nil bus | `t.Fatalf("hextest: events: Bus is nil")`; the returned recorder records nothing. |
| A watched event is never emitted | `AssertEmitted` reports the emitted event names; `AssertNotEmitted` and `AssertEmittedCount` report the observed count. |
| `RecordingQueue` has no message for a topic | `AssertPublished` lists the published topics; `AssertPublishedCount` reports got/want. |
| `RecordingCache` key is present when it should be missing | `AssertMissing` reports the key and current value; `AssertPresent` reports a missing key or lookup error. |
| `TempDisk` path is missing, wrong type, or wrong content | The matching assertion reports the path and the mismatch; assertions never call `t.Fatal`. |
| A recording/assertion helper is called on a nil receiver | Queue and cache methods return an error; assertions are no-ops instead of panicking; disk assertions are no-ops. |

## Threading and ownership

- The returned `*hex.App` is owned by the test: `NewApp` shuts it down, the test
  may use it until the test returns. Do not hand it to a goroutine that outlives
  the test. The `*sql.DB` from `NewSQLiteDB` has the same ownership: the test
  owns it until `t.Cleanup` runs.
- `EventRecorder`, `RecordingQueue`, and `RecordingCache` guard their logs with a
  mutex, so concurrent `Emit`, `Publish`, and cache calls are safe under
  `-race`. `TempDisk` is a normal real directory; each call has its own root.
  The returned records and operation slices are copies, but payload values
  inside event args are shared as the bus shares them.
- `NewEventRecorder` unsubscribes in `t.Cleanup`; `NewRecordingQueue` closes in
  `t.Cleanup`; `NewDisk` relies on `t.TempDir` cleanup. `RecordingCache` owns no
  goroutines or handles and schedules no cleanup; it never closes the wrapped
  cache.
- `NewApp` is not goroutine-safe to call concurrently from one `*testing.T`
  (the `*testing.T` methods it uses are not). Call it once per test, on the test
  goroutine.
- Providers that start goroutines own them; `Shutdown` is where they stop. A
  provider that forgets to stop one leaves it running for the rest of the test
  binary. Audit new providers in their `Shutdown`.
- The App's `context.Background()` means boot never times out. A slow provider
  makes a slow test with no deadline; use manual assembly with a timeout when
  that matters.

## References

- GoDoc: [`hex/hextest`](https://pkg.go.dev/github.com/jordanbrauer/hex/hextest),
  [`hex`](https://pkg.go.dev/github.com/jordanbrauer/hex)
- Tests: `hextest/hextest_test.go` (SQLite harness),
  `hextest/events_test.go`, `hextest/queue_test.go`, `hextest/cache_test.go`,
  `hextest/disk_test.go`, `examples/widgets/database/seeders/seeders_test.go`,
  `examples/swapi/main_test.go`, `examples/parity/fixtures_test.go`,
  `examples/parity/app_test.go`, `examples/parity/http_test.go`,
  `cmd/hex/app/command/make/harness_test.go`
- Related: [[App]], [[Providers]], [[Container]], [[Environments]],
  [[Configuration]], [[Web testing]], [[Testing a hex app]]
