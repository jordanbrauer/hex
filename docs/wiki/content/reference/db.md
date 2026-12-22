---
title: Database
summary: "Driver-agnostic database/sql opening, pool tuning, embedded golang-migrate migrations for SQLite and Postgres, the db provider's lazy lifecycle, and the integration-test fixture."
aliases: [db, hex/db, database, sql, sqlite, postgres, migrations, migrate, schema migrations, connection pool, hex/db/sqlite, hex/db/postgres]
tags: [reference, database]
verified_until: 2027-06-08
infobox:
  package: "`hex/db`"
  provider: "`hex/db/provider`"
  config: "`database.*` ([[Configuration]])"
  related: "[[Providers]], [[Configuration]], [[Container]], [[Lua bindings]], [[Model]]"
---

# Database

`hex/db` opens and tunes a `*sql.DB`, and `hex/db/sqlite` plus `hex/db/postgres`
run [golang-migrate](https://github.com/golang-migrate/migrate) migrations
against it. The package imports no SQL driver and no migration driver
(ADR-0004, `docs/adr/0004-db-package-is-driver-agnostic.md`): the application
blank-imports the driver it uses, so a binary links only the driver it needs.

You use it wherever an app talks to a relational database. The rest of the
stack's access to the connection is the container binding: `hex/db/provider`
binds `*sql.DB` under `"db"`, and the Lua `db` module queries the same handle.

## When to use it

- In `main` or a test, when you want a connection without the provider —
  `db.Open` validates the config, applies pool settings and pragmas, and pings
  so a bad DSN fails at startup.
- Through `hex/db/provider` in a hex app, so the connection opens during
  Bootstrap, closes on Shutdown, and is addressable as `"db"`.
- With `hex/db/sqlite` or `hex/db/postgres` when you ship migrations inside the
  binary as an `embed.FS`.
- With `db.Tune` when something else opened the `*sql.DB` (a driver that needs
  special setup) and you still want hex's uniform tuning and ping.

Do not use it for an ORM, query builder, or transaction helper; `hex/db` has
none of those — you write `database/sql` calls against the returned handle. The
model layer lives in [[Model|hex/model]]: models own a repository port in
`domain/<name>/`, SQL adapters live in `infrastructure/<dialect>/`, and raw SQL
migrations stay standalone files. Do not put a second connection in the same app
under a different name unless it points at a different database — one `*sql.DB`
is already a pool.

## The mental model

```text
db.Open(ctx, Config)          sql.Open → [pool settings] → [pragmas] → PingContext
  │                               │            │             │            │
  │                               │            │             │            └── fails fast on a bad DSN
  │                               │            │             └── ExecContext, verbatim, once
  │                               │            └── only positive values are applied
  │                               └── the driver name must be blank-imported
  └── returns a *sql.DB the caller owns and closes

hex/db/provider
  Register → bind lazy singleton "db" (no I/O)
  Boot     → read database.* config → BeforeOpen → Open → AfterOpen → BeforeMigrate → Migrator
  Shutdown → Close

hex/db/{sqlite,postgres}.Migrate(sqldb, fs.FS, dir)
  └── golang-migrate over an iofs source; the caller keeps ownership of sqldb
```

Two ownership rules follow from that picture:

- **The opener closes.** `db.Open` never hands back a connection it will close,
  and the migrators never close the `*sql.DB` they are given (even though
  golang-migrate's own `Migrate.Close` would). The Postgres migrator leases one
  connection for the call and closes its driver before returning, releasing
  that connection back to the pool. The provider closes its connection in
  `Shutdown`.
- **The driver is the application's import.** If `sql.Open` reports an unknown
  driver, the blank import is missing, not the config.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Config` | `type Config struct` | Driver, DSN, pragmas, pool tuning. See below. |
| `Open` | `func Open(ctx context.Context, cfg Config) (*sql.DB, error)` | Opens, tunes, pings. Closes the handle if tuning or the ping fails. |
| `Tune` | `func Tune(ctx context.Context, sqldb *sql.DB, cfg Config) error` | Pool settings, pragmas, ping — for a handle you opened yourself. |
| `sqlite.Migrate` | `func Migrate(sqldb *sql.DB, migrations fs.FS, dir string) error` | Applies every pending Up. Treats `migrate.ErrNoChange` as success (`nil`). |
| `sqlite.MigrateDown` | `func MigrateDown(sqldb *sql.DB, migrations fs.FS, dir string) error` | Rolls back every applied migration. |
| `sqlite.MigrateSteps` | `func MigrateSteps(sqldb *sql.DB, migrations fs.FS, dir string, n int) error` | `n > 0` up, `n < 0` down. |
| `sqlite.DefaultPath` | `func DefaultPath(appName string) (string, error)` | Per-user state path `<state>/<app>/<app>.db`; creates the parent directory (0700). Linux uses `$XDG_STATE_HOME` or `~/.local/state`, macOS Application Support, Windows `%LOCALAPPDATA%`. |
| `postgres.Migrate`, `MigrateDown`, `MigrateSteps` | same signatures | The Postgres migration driver. |

`Config` fields:

| Field | Type | Meaning |
|---|---|---|
| `Driver` | `string` | The `sql.Open` driver name. Required; must be blank-imported by the caller. |
| `DSN` | `string` | Driver-specific data source name. Required. |
| `Pragmas` | `[]string` | Statements executed once, verbatim, through `ExecContext` right after opening. |
| `MaxOpenConns` | `int` | `SetMaxOpenConns` when `> 0`. |
| `MaxIdleConns` | `int` | `SetMaxIdleConns` when `> 0`. |
| `ConnMaxLifetime` | `time.Duration` | `SetConnMaxLifetime` when `> 0`. |
| `ConnMaxIdleTime` | `time.Duration` | `SetConnMaxIdleTime` when `> 0`. |

Zero pool values mean "leave the driver default": `Open` never calls a setter
with `0`, because `SetMaxOpenConns(0)` means unlimited and would quietly undo a
deliberate default.

Migrations take an `fs.FS`, so the fixture can be an embedded `//go:embed`
filesystem in production and any other `fs.FS` (`os.DirFS`, a `testing/fstest`
map, or the embedded FS itself) in tests. An empty `dir` means the FS root. The
directory is read before any migration runs, so a typo fails with
`sqlite: open embedded migrations dir "…"` rather than a half-applied schema.
For app tests, `hextest.NewSQLiteDB` wraps open + migrate + optional seed and
cleanup against a temp-dir SQLite file ([[App in tests]]).

## Drivers

| Driver name | Import | DSN | Notes |
|---|---|---|---|
| `sqlite` | `_ "modernc.org/sqlite"` | `":memory:"`, `"file:app.db"`, `"file:app.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"` | Pure Go, no cgo. `modernc.org/sqlite` is a direct dependency of hex (tests use it), but your binary still needs its own blank import. |
| `postgres` | `_ "github.com/lib/pq"` or pgx's `stdlib` | `"postgres://user:pass@host:5432/db?sslmode=disable"` | The provider default DSN is SQLite, so a Postgres app overrides `database.driver` and `database.dsn`. |

Two SQLite habits are worth adopting from the start:

- **Per-connection pragmas belong in the DSN.** `Config.Pragmas` runs each
  statement once, on whichever pooled connection the driver picked. Settings
  that must hold for every connection — `foreign_keys`, `busy_timeout`,
  `journal_mode` under a pool — go in the DSN as `_pragma=<name>(<value>)`, the
  same form `hex/queue/sqlite` documents.
- **`:memory:` is per connection.** Two connections out of one pool are two
  different empty databases. Pair `:memory:` with `MaxOpenConns: 1` (or a
  `file:` DSN) so migrations and queries see the same schema.

The driver name is also constrained by configuration. The embedded
`database.cue` narrows `driver` to `"sqlite" | "postgres"`; CUE unification
cannot widen a union, so a different driver needs the framework schema out of
the sources stack as well as its own blank import.

`Config.Pragmas` is as literal as it looks: `"PRAGMA foreign_keys = ON"` for
SQLite, `"SET TIME ZONE 'UTC'"` for Postgres. hex adds no keyword.

## Migrations

Migration files follow golang-migrate's naming rule — one Up and one Down file
per version, sharing the numeric prefix:

```text
migrations/
  001_create_widgets.up.sql
  001_create_widgets.down.sql
  002_add_widget_color.up.sql
  002_add_widget_color.down.sql
```

The SQLite fixtures those filenames come from are four small files (the
Postgres fixtures under `db/postgres/testdata` differ in dialect — `BIGSERIAL`
instead of `INTEGER PRIMARY KEY AUTOINCREMENT`, for instance):

```sql
-- 001_create_widgets.up.sql
CREATE TABLE widgets (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL
);

-- 001_create_widgets.down.sql
DROP TABLE widgets;

-- 002_add_widget_color.up.sql
ALTER TABLE widgets ADD COLUMN color TEXT DEFAULT 'red';

-- 002_add_widget_color.down.sql
ALTER TABLE widgets DROP COLUMN color;
```

golang-migrate tracks state in a `schema_migrations` table with one row: the
current version and a `dirty` flag. A migration that fails mid-file leaves the
row dirty, and every later `Migrate` refuses to run until you fix the schema and
force the version — hex does not mask that, it wraps the error and returns it.

Behaviour shared by both dialects:

| Call | Effect | On no-op |
|---|---|---|
| `Migrate` | Apply all pending Up migrations. | Returns `nil` when the schema is already current. |
| `MigrateDown` | Roll back every applied migration. | Returns `nil` when nothing is applied. |
| `MigrateSteps(n)` | Move `n` migrations: positive up, negative down. | `n = 0` returns `nil`; a step past either end errors (see below). |

Stepping past the end is not a silent no-op. At the newest version (or at a
version with no predecessor) the step fails with
`sqlite: migrate steps 1: file does not exist`; asking for more down-steps than
there are applied migrations fails with
`sqlite: migrate steps -3: limit 2 short`. The Postgres driver reports the same
golang-migrate errors through its own wrapper. `Migrate` and `MigrateDown` are
the idempotent pair: they return `nil` when there is nothing to do.

Each call builds a fresh migrator over an `iofs` source and never closes the
caller's `*sql.DB`. The `iofs` source holds no external resources to release.
The Postgres migrator leases one connection with `sqldb.Conn` and initializes
the driver with `WithConnection`, which does not own the caller's `*sql.DB`;
it closes the migrator before returning (on errors too), releasing that
connection back to the pool. Repeated Postgres migration calls therefore keep
no connections checked out, and `MaxOpenConns: 1` does not deadlock. The SQLite
driver holds no lease and its `Close` would close the caller's handle, so hex
leaves that migrator unclosed.

## Provider

`hex/db/provider` is the default service provider. Its `Register` only binds a
lazy singleton — `Boot` does the I/O.

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"db"` | Container name for the `*sql.DB`. |
| `Namespace` | `"database"` | Config namespace read for driver, DSN, pool and pragmas. |
| `Migrator` | `nil` | `func(*sql.DB) error` run after the connection is open and pinged. |
| `DefaultDSN` | `nil` | `func() (string, error)` resolves an empty `database.dsn` at Boot and writes the value back to the config Store. |
| `BeforeOpen` | `nil` | Rewrites the `db.Config` before it is used. |
| `AfterOpen` | `nil` | Runs after a successful open; an error closes the connection and aborts Boot. |
| `BeforeMigrate` | `nil` | Runs after `AfterOpen`, before `Migrator` — and only when a `Migrator` is set. |

The provider also exports `Configs()`, the embedded `database.toml` and
`database.cue`. Add it to `config.Provider.Sources` before your own config
directory (see [[Configuration]]):

```toml
# database.toml contributed by hex/db/provider
driver = "sqlite"
dsn = ""

[pool]
max_open_conns = 25
max_idle_conns = 5
conn_max_lifetime = "1h"
conn_max_idle_time = "10m"

pragmas = []
```

| Config key | `db.Config` field |
|---|---|
| `database.driver` | `Driver` |
| `database.dsn` | `DSN` |
| `database.pragmas` | `Pragmas` |
| `database.pool.max_open_conns` | `MaxOpenConns` |
| `database.pool.max_idle_conns` | `MaxIdleConns` |
| `database.pool.conn_max_lifetime` | `ConnMaxLifetime` |
| `database.pool.conn_max_idle_time` | `ConnMaxIdleTime` |

The schema contribution is:

```cue
// database.cue contributed by hex/db/provider
driver!: "sqlite" | "postgres"
// An empty dsn is resolved by db/provider.DefaultDSN at Boot.
dsn!:    string

pool?: {
	max_open_conns?:     int & >=0
	max_idle_conns?:     int & >=0
	conn_max_lifetime?:  string
	conn_max_idle_time?: string
}

pragmas?: [...string]
```

The embedded `database.dsn` is empty. A provider with no `DefaultDSN` fails at
Boot with `db: Config.DSN is required`; a scaffold sets `DefaultDSN` to
`sqlite.DefaultPath(<binary>)`, which resolves to the OS per-user state
directory (Linux `$XDG_STATE_HOME/<binary>/<binary>.db` or
`~/.local/state/<binary>/<binary>.db`, macOS
`~/Library/Application Support/<binary>/<binary>.db`, Windows
`%LOCALAPPDATA%\<binary>\<binary>.db`) and creates the directory. Set
`database.dsn` in `config/database.toml` or via an environment binding to
override the default; a configured DSN bypasses `DefaultDSN`. Postgres apps
always configure an explicit DSN.

Lifecycle notes that matter in practice:

- **Resolving `"db"` before Boot fails on purpose.** The singleton's factory
  returns `db/provider: connection not yet opened (Boot has not run)` rather
  than a nil handle or a lazily-opened second connection.
- **A failed hook closes the connection.** `AfterOpen`, `BeforeMigrate`, and
  `Migrator` failures all close the `*sql.DB` before returning, so a failed
  Bootstrap leaks no pool.
- **Shutdown is idempotent.** It closes the connection and clears the field;
  a second call is a no-op.
- **Register installs the Lua module.** When a shared `hex/lua` environment is
  bound (register `hex/lua/provider` first), the provider preloads the `db`
  module and resolves the `*sql.DB` on the first `require("db")`, not at
  Register time. An app without Lua is unaffected.

A complete provider-wired program — the embedded migrations, the config
override, the migrator closure, and the resolved connection:

```go
package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"testing/fstest"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	dbprovider "github.com/jordanbrauer/hex/db/provider"
	"github.com/jordanbrauer/hex/db/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	ctx := context.Background()

	app := hex.New()

	if err := app.Register(
		&configprovider.Provider{Sources: []fs.FS{configfs()}},
		&dbprovider.Provider{
			DefaultDSN: func() (string, error) {
				return sqlite.DefaultPath("demo")
			},
			Migrator: func(conn *sql.DB) error {
				return sqlite.Migrate(conn, migrations, "migrations")
			},
		},
	); err != nil {
		log.Fatal("register: ", err)
	}

	if err := app.Bootstrap(ctx); err != nil {
		log.Fatal("bootstrap: ", err)
	}

	defer func() { _ = app.Shutdown(ctx) }()

	conn, err := container.Make[*sql.DB](app, "db")
	if err != nil {
		log.Fatal("resolve: ", err)
	}

	if _, err := conn.ExecContext(ctx,
		"INSERT INTO widgets (name) VALUES (?)", "sprocket"); err != nil {
		log.Fatal("insert: ", err)
	}

	var name string
	if err := conn.QueryRowContext(ctx, "SELECT name FROM widgets WHERE id = 1").Scan(&name); err != nil {
		log.Fatal("query: ", err)
	}

	fmt.Println("migrated, first widget:", name)
}

// configfs stands in for the application's config/ directory.
func configfs() fs.FS {
	toml := []byte(`driver = "sqlite"
dsn = ":memory:"

[pool]
max_open_conns = 1
max_idle_conns = 1
`)

	return fstest.MapFS{"database.toml": &fstest.MapFile{Data: toml}}
}
```

```text
INFO db/provider: ready driver=sqlite
migrated, first widget: sprocket
```

Two things in that program are load-bearing. The imports `configprovider` and
`dbprovider` are aliased because two packages named `provider` would otherwise
collide — the compiler forces it here. A scaffolded app imports the config
provider unaliased and aliases the same `dbprovider`; the extra `configprovider`
alias appears only when a program imports both. And the `:memory:` DSN is paired
with `max_open_conns = 1` so the migration and the query share one database.

## Example: open, migrate, query, step back

The direct path, no provider. It opens a temporary file-backed SQLite database
with WAL and a busy timeout in the DSN, applies two migrations, inserts a row,
reads it back, and steps one migration down:

```go
package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/db"
	"github.com/jordanbrauer/hex/db/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type widget struct {
	ID    int64
	Name  string
	Color string
}

func main() {
	ctx := context.Background()

	dir, err := os.MkdirTemp("", "hex-db-*")
	if err != nil {
		log.Fatal(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	dsn := "file:" + filepath.Join(dir, "widgets.db") +
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"

	conn, err := db.Open(ctx, db.Config{
		Driver:       "sqlite",
		DSN:          dsn,
		MaxOpenConns: 1,
	})
	if err != nil {
		log.Fatal("open: ", err)
	}

	defer func() { _ = conn.Close() }()

	if err := sqlite.Migrate(conn, migrations, "migrations"); err != nil {
		log.Fatal("migrate: ", err)
	}

	if _, err := conn.ExecContext(ctx,
		"INSERT INTO widgets (name, color) VALUES (?, ?)", "sprocket", "blue"); err != nil {
		log.Fatal("insert: ", err)
	}

	rows, err := widgetsIn(ctx, conn)
	if err != nil {
		log.Fatal("query: ", err)
	}

	for _, w := range rows {
		fmt.Printf("widget %d: %s (%s)\n", w.ID, w.Name, w.Color)
	}

	if err := sqlite.MigrateSteps(conn, migrations, "migrations", -1); err != nil {
		log.Fatal("migrate steps: ", err)
	}

	version, dirty, err := versionOf(ctx, conn)
	if err != nil {
		log.Fatal("version: ", err)
	}

	fmt.Printf("version %d (dirty: %t)\n", version, dirty)
}

func widgetsIn(ctx context.Context, conn *sql.DB) ([]widget, error) {
	rows, err := conn.QueryContext(ctx, "SELECT id, name, color FROM widgets ORDER BY id")
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var out []widget

	for rows.Next() {
		var w widget
		if err := rows.Scan(&w.ID, &w.Name, &w.Color); err != nil {
			return nil, err
		}

		out = append(out, w)
	}

	return out, rows.Err()
}

func versionOf(ctx context.Context, conn *sql.DB) (uint, bool, error) {
	var (
		version int64
		dirty   bool
	)

	err := conn.QueryRowContext(ctx, "SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty)

	return uint(version), dirty, err
}
```

```text
widget 1: sprocket (blue)
version 1 (dirty: false)
```

## Transactions

`hex/db` deliberately ships no `Transaction(ctx, fn)` helper. A transaction is
`database/sql`'s: begin from a context, defer a rollback, commit explicitly.

```go
func transfer(ctx context.Context, conn *sql.DB, from, to, amount int64) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit

	if _, err := tx.ExecContext(ctx, "UPDATE accounts SET balance = balance - ? WHERE id = ?", amount, from); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "UPDATE accounts SET balance = balance + ? WHERE id = ?", amount, to); err != nil {
		return err
	}

	return tx.Commit()
}
```

The deferred `Rollback` after a `Commit` returns `sql.ErrTxDone`, which is why
the error is discarded. Pass `nil` options for the driver's default isolation
level, or `&sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true}` when
the transaction needs it.

A failed migration leaves the version row dirty, and hex ships no repair
command: recovering means forcing the version with golang-migrate itself
(`migrate force <version>`) after you have fixed the schema by hand.

## Integration tests

Postgres-backed tests are out-of-band, both locally and in CI. The convention in
this repository — worth copying in an app that has a database to test — is:

- test files carry `//go:build integration`, so the default `go test ./...` does
  not compile or run them;
- the suite reads `HEX_TEST_POSTGRES_DSN` and calls `t.Skip` cleanly when it is
  unset, so a unit run needs no server;
- the role in that DSN needs `CREATE DATABASE`: every test provisions a
  uniquely named database through a maintenance connection and drops it in
  `t.Cleanup`, which makes the suite `t.Parallel`-safe with no shared schema
  state;
- fixtures are real `.sql` files under `testdata/`, embedded with `//go:embed` —
  no SQL literals in Go.

`compose.yaml` pins the fixture, and the justfile drives it:

```bash
just postgres-up        # postgres:17-alpine with a healthcheck, on port 5433
just test-integration   # HEX_TEST_POSTGRES_DSN defaulted to that fixture
just postgres-down      # stop and delete the volume
```

The default DSN `test-integration` exports is
`postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable`. Port
5433 keeps the fixture clear of a developer's own server on 5432. Export your
own `HEX_TEST_POSTGRES_DSN` to point the same suite at another server; the
recipe honours an already-set value.

CI's `qa` job also runs `go vet -tags=integration ./...`, so tagged code cannot
rot by not compiling; add that command to your own gate if you copy the pattern.
If your app's integration test needs a Postgres-specific identifier quoter,
`github.com/lib/pq` is already a direct dependency here for exactly that reason.

## Failure modes

| Situation | Error |
|---|---|
| `Config.Driver` empty | `db: Config.Driver is required` |
| `Config.DSN` empty | `db: Config.DSN is required` (or `db/provider: default dsn is empty` when `DefaultDSN` returns `""`) |
| `DefaultDSN` fails | `db/provider: resolve default dsn: …` |
| Driver not blank-imported | `db: open <driver>: sql: unknown driver "<driver>" (forgotten import?)` |
| DSN the driver cannot parse | `db: ping: …` — the immediate ping surfaces it, because `sql.Open` itself is lazy for most drivers (a driver that validates in `sql.Open` reports `db: open <driver>: …`) |
| Server unreachable, bad credentials | `db: ping: …` — `Open` pings, so the failure surfaces at startup |
| A pragma fails | `db: exec "<statement>": …` |
| Migration directory missing | `sqlite: open embedded migrations dir "…"` / `postgres: …` |
| A migration fails | wrapped `migrate` error; the version row stays dirty |
| Resolve `"db"` before Boot | `db/provider: connection not yet opened (Boot has not run)` |
| `config` binding absent | `db/provider: resolve config: …` |

## Threading and ownership

- `*sql.DB` is a pool and is safe for concurrent use; the container binding is
  a singleton, so every consumer shares one pool.
- `db.Open` returns a handle the caller closes. The provider closes its own.
- The migrators never close the handle; the Postgres migrator releases its
  per-call leased connection before returning. They also never share a migrator,
  so two concurrent migration calls against the same database can race. Run
  migrations once, at startup, before serving traffic.
- SQLite allows one writer at a time. WAL plus a `busy_timeout` in the DSN turns
  most contention into a short wait instead of `SQLITE_BUSY`; a single
  `MaxOpenConns: 1` is the blunt alternative and is what `:memory:` requires
  anyway.

## References

- GoDoc: [`hex/db`](https://pkg.go.dev/github.com/jordanbrauer/hex/db),
  [`hex/db/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/db/provider),
  [`hex/db/sqlite`](https://pkg.go.dev/github.com/jordanbrauer/hex/db/sqlite),
  [`hex/db/postgres`](https://pkg.go.dev/github.com/jordanbrauer/hex/db/postgres)
- ADR-0004 (`docs/adr/0004-db-package-is-driver-agnostic.md`) — why hex imports
  no driver and no migration tooling.
- ADR-0005 (`docs/adr/0005-toml-config-with-yaml-env-map.md`) — how
  `database.toml`, `database.cue`, and `env.yaml` cooperate.
- Tests: `db/db_test.go`, `db/sqlite/sqlite_test.go`,
  `db/postgres/migrate_integration_test.go`, `db/provider/provider_test.go`
- Related: [[Configuration]], [[Providers]], [[Container]], [[Lua bindings]],
  [[Testing a hex app]], [[Model]], [[Database and migrations]]
