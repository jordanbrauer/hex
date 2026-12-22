---
title: Database and migrations
summary: "Scaffold a SQLite app (and switch it to Postgres), generate a domain and its adapter, write embedded migrations, apply them at boot and by hand, wire a query route, and test the repository against a real database."
aliases: [database and migrations, migrations guide, database guide, repositories and adapters, sqlite guide, postgres guide]
tags: [guides, database]
owner: "@jordanbrauer"
verified_until: 2027-06-08
---

# Database and migrations

This guide builds the persistence half of a hex app. It scaffolds an app with
SQLite, generates a domain and its repository adapter, writes a migration that
matches that domain, applies it at boot, serves a query route over the
repository, and runs the same migrations by hand. Then it tests the repository
against a throwaway database and shows the conventions the Postgres suite uses.

The stack it ends with is four layers, each replaceable on its own:

```text
HTTP handler → domain.Service → domain.Repository (port) → infrastructure adapter → *sql.DB
                                                                                        │
                                           hex/db/provider binds "db", opens, migrates, closes
```

Every command and snippet below ran against the current scaffolder and runtime.
The exact API is in [[Database]], the config keys are in [[Configuration]], and
the driver-agnostic decision is ADR-0004
(`docs/adr/0004-db-package-is-driver-agnostic.md`).

## Before you start

- The `hex` CLI from [[Install and scaffold your first project]], on your
  `PATH`.
- Go 1.26 or newer.
- An empty parent directory to scaffold into. A temp directory is fine; delete
  it when you finish.

The commands assume a released CLI. If yours came from a checkout, its
pseudo-version is not on the module proxy, so add the `go mod edit -replace`
step from the install guide's troubleshooting section before `go mod tidy`.

## Scaffold a project with SQLite

```bash
hex init ledger --module example.com/ledger --db sqlite --web --yes
```

```text
→ /path/to/ledger/
→ /path/to/ledger/main.go
...
→ /path/to/ledger/app/provider/database.go
→ /path/to/ledger/config/database.toml
→ /path/to/ledger/database/migrations.go
→ /path/to/ledger/database/migrations/00000000000000_init.up.sql
→ /path/to/ledger/database/migrations/00000000000000_init.down.sql
→ /path/to/ledger/app/provider/web.go
...

hex project created at ledger

Next steps:
  cd ledger
  go mod tidy
  go run .
```

`--db sqlite` is what writes the database provider, `config/database.toml`,
and the migrations fileset; the full file list is in [[hex init]]. `--web` adds
the server and routes provider this guide wires a route into.

Install the module graph:

```bash
cd ledger
go mod tidy
```

The scaffold leaves `database.dsn` empty. Boot resolves it through
`sqlite.DefaultPath("ledger")` to the OS per-user state directory (Linux
`$XDG_STATE_HOME/ledger/ledger.db` or
`~/.local/state/ledger/ledger.db`, macOS
`~/Library/Application Support/ledger/ledger.db`, Windows
`%LOCALAPPDATA%\ledger\ledger.db`) and creates the directory, so there is no
repo-local `data/` directory to pre-create:

```bash
go run .
```

The app boots and prints the command tree. Only one line is the database
talking:

```text
2026/12/08 12:04:14 INFO db/provider: ready driver=sqlite
```

That is Bootstrap applying the scaffolded migrations. The
`00000000000000_init.*.sql` pair is empty — replace or delete it once you add a
real migration.

## Read the database provider

`app/provider/database.go` is the whole wiring. It holds the SQL driver's blank
import, the runtime default-DSN resolver, the migrator closure, and two
commented hooks:

```go
func Database() *provider.Provider {
	return &provider.Provider{
		Namespace: "database",
		Binding:   "db",
		// An empty database.dsn resolves at Boot to the per-user state path.
		DefaultDSN: func() (string, error) {
			return sqlite.DefaultPath("ledger")
		},
		Migrator: func(db *sql.DB) error {
			return sqlite.Migrate(db, database.Migrations, database.MigrationsDir)
		},

		// BeforeOpen: func(ctx context.Context, cfg hexdb.Config) hexdb.Config { ... },
		// AfterOpen: func(ctx context.Context, db *sql.DB) error { ... },
	}
}
```

The provider's lifecycle is the one from [[Providers]]:

- **Register** binds a lazy `"db"` singleton. No I/O, so resolving `"db"` before
  Boot fails on purpose with `db/provider: connection not yet opened (Boot has
  not run)`.
- **Boot** reads `database.*` and passes it through `BeforeOpen`, opens and
  pings the connection, then runs `AfterOpen`, `BeforeMigrate`, and `Migrator`.
- **Shutdown** closes the pool. A `Migrator`, `AfterOpen` or `BeforeMigrate`
  failure closes it too, so a failed Bootstrap leaks no connection.

`config/database.toml` is the app-owned copy of the provider's defaults, written
for this project:

```toml
driver = "sqlite"
# Empty dsn resolves at runtime to the OS per-user state directory.
dsn    = ""

[pool]
max_open_conns = 1
```

Set `database.dsn` to an explicit path to override the per-user default; its
parent directory must exist, because SQLite does not create parent directories.
`max_open_conns = 1` is the scaffold's SQLite default: one writer, no lock
contention. `database.cue` (contributed by the provider) narrows `driver` to
`"sqlite" | "postgres"` and accepts an empty DSN string (resolved by
`DefaultDSN` at Boot; without a resolver Boot reports `db: Config.DSN is
required`), and validation runs before Boot — a typo'd driver fails as a CUE
conflict, not as a `sql.Open` error.

> [!NOTE]
> `hex/db` imports no SQL driver on purpose (ADR-0004): a program that imports
> only `hex/db` gets `sql: unknown driver "sqlite" (forgotten import?)` from
> `sql.Open`, however correct `database.toml` is. In a scaffold the driver
> arrives twice — explicitly through the blank import in
> `app/provider/database.go`, and transitively because `hex/db/sqlite` (or
> `hex/db/postgres`) pulls in golang-migrate's dialect package, which registers
> it. Keep the blank import: it names the driver the app depends on instead of
> borrowing a migration package's side effect.

## Switch to Postgres

A second scaffold shows the dialect switch. Do this in a fresh directory rather
than reconfiguring the SQLite project, because the generator only writes the
dialect at scaffold time:

```bash
hex init ledger --module example.com/ledger --db postgres --web --yes
```

The difference is confined to three places:

- `config/database.toml` ships `driver = "postgres"` and
  `dsn = "postgres://localhost:5432/ledger?sslmode=disable"`, with a pool sized
  for a server (`max_open_conns = 10`, `conn_max_lifetime = "1h"`).
- `go.mod` requires `github.com/lib/pq v1.10.9` instead of
  `modernc.org/sqlite`, and `app/provider/database.go` blank-imports
  `_ "github.com/lib/pq"`.
- The migrator closure calls `postgres.Migrate` instead of `sqlite.Migrate`.
  Same signature, different dialect driver.

Three things change by hand:

- **Migration SQL is dialect-specific.** `hex make migration` always emits
  SQLite DDL (`INTEGER PRIMARY KEY AUTOINCREMENT`, `TIMESTAMP`), whatever
  `--db` the project used. Rewrite a Postgres migration to `BIGSERIAL` /
  `TIMESTAMPTZ`.
- **Query placeholders follow the driver.** `lib/pq` binds `$1, $2`; SQLite
  binds `?`. The repository below is SQLite-shaped for that reason.
- **Keep the DSN out of the committed TOML.** Put a `database.dsn:
  DATABASE_DSN` binding in `config/env.yaml` and read the value from the
  environment, as [[Configure environments and secrets]] shows.

## Generate the domain and its adapter

```bash
hex make domain account
```

```text
→ /path/to/ledger/domain/account/account.go
→ /path/to/ledger/domain/account/repository.go
→ /path/to/ledger/domain/account/service.go
→ /path/to/ledger/domain/account/errors.go
```

The domain package is infrastructure-free. `repository.go` declares the port the
adapter must satisfy:

```go
type Repository interface {
	Store(ctx context.Context, account *Account) error
	Get(ctx context.Context, id string) (*Account, error)
	List(ctx context.Context) ([]*Account, error)
	Delete(ctx context.Context, id string) error
}
```

`errors.go` gives you `account.ErrNotFound` and `account.ErrConflict` as
`hex/errors` sentinels, and `service.go` holds the use-cases over the port.

`hex make domain` remains ordinary domain scaffolding. When you want a
[[Model|hex/model]] with declarative tags, default CRUD plus custom actions,
shared validation/hooks/transactions, and HTTP/Lua/CLI/MCP projections, use
`hex make model <name> --adapter sqlite|postgres` instead: it emits the model
struct and a `model.Query[T]` port (`Query(ctx) model.Query[T]`), raw SQL
migrations, catalog wiring, and the SQL adapter in `infrastructure/<dialect>/`.
See [[Build a model-first app]]
and [[hex make]].

```bash
hex make adapter account --dialect sqlite
```

```text
→ /path/to/ledger/infrastructure/sqlite/account_repository.go
```

The adapter is a `*sql.DB` field, a constructor, four `panic("not implemented")`
stubs, and a compile-time assertion that it satisfies the port. It wires
nothing into `app/boot.go` — you construct it where the service is constructed.

Adapters pick their own dialect, independent of the app's primary connection.
Generate the domain first, because the adapter imports it:

```bash
hex make adapter account --dialect postgres
```

```text
→ /path/to/ledger/infrastructure/postgres/account_repository.go
```

The generated `Service.Create` calls `New(id)`, and the generated
`Account` struct has only `ID`, `CreatedAt`, `UpdatedAt`. Give the aggregate a
field the migration can store:

```go
// domain/account/account.go
type Account struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// New constructs a new Account. Add required fields as parameters.
func New(id, name string) *Account {
	now := time.Now().UTC()

	return &Account{
		ID:        id,
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
	}
}
```

```go
// domain/account/service.go
func (s *Service) Create(ctx context.Context, id, name string) (*Account, error) {
	account := New(id, name)

	if err := s.repo.Store(ctx, account); err != nil {
		return nil, err
	}

	return account, nil
}
```

The scaffold is not born `gofmt`-clean — `root.go`'s marker comment and
`routes.go`'s blank import need a pass — and the lines a generator inserts into
an existing file, such as `Migrate(app),` in `root.go`, need one too. Run
`gofmt -s -w .` (or `just fmt` in the scaffolded project) before committing.

## Write the migration

```bash
hex make migration create_accounts_table
```

```text
→ /path/to/ledger/database/migrations/20261208170418_create_accounts_table.up.sql
→ /path/to/ledger/database/migrations/20261208170418_create_accounts_table.down.sql
```

The timestamp is UTC `yyyyMMddHHmmss`: lexically sortable, unique to the second,
and the version golang-migrate records. One Up and one Down file per version,
sharing the prefix. Write both: a missing direction is treated as an empty
migration, so the version still moves while no SQL runs — a missing Down file
makes `--steps -1` bump the version over an unchanged schema.

The stub's DDL does not know your domain. `id` is a `TEXT` key here because the
aggregate's `ID` is a `string`; the generated `INTEGER PRIMARY KEY
AUTOINCREMENT` would need an `int64` field instead:

```sql
-- 20261208170418_create_accounts_table.up.sql
CREATE TABLE IF NOT EXISTS accounts (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

```sql
-- 20261208170418_create_accounts_table.down.sql
DROP TABLE IF EXISTS accounts;
```

The Down file must actually undo the Up. `MigrateDown` and a negative
`MigrateSteps` run these files, and a `DROP` that does not match the `CREATE`
leaves the schema half-reverted while golang-migrate records the version as
moved.

`database/migrations.go` embeds the directory, which is what lets migrations
ship in the binary:

```go
//go:embed migrations/*.sql
var Migrations embed.FS

// MigrationsDir is the subdirectory within Migrations that holds SQL files.
const MigrationsDir = "migrations"
```

## Apply migrations at boot

Bootstrap applies every pending Up migration, so booting is the normal way to
migrate a development database:

```bash
go run . run inspect.lua
```

The `run` command executes a Lua script against the booted app, and the `db`
module is installed by the database provider. A scratch script is enough to see
the schema:

```lua
-- inspect.lua
local db = require("db")

local rows, err = db.query("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
if err ~= nil then
  error(err)
end

local names = {}
for _, row in ipairs(rows) do
  table.insert(names, row.name)
end

print("tables: " .. table.concat(names, ", "))

local row, err = db.query_one("SELECT version, dirty FROM schema_migrations")
if err ~= nil then
  error(err)
end

print("version " .. row.version .. " (dirty: " .. row.dirty .. ")")
```

```text
2026/12/08 12:04:29 INFO db/provider: ready driver=sqlite
tables: accounts, schema_migrations
version 20261208170418 (dirty: 0)
```

`schema_migrations` is golang-migrate's bookkeeping table: one row with the
current version and a `dirty` flag. SQLite returns that flag as `0`/`1`.
Booting again is a no-op — `Migrate` treats "already at the newest version" as
success.

## Implement the repository

The adapter is where `database/sql` lives. Fill in the four stubs:

```go
// Package sqlite holds sqlite-backed infrastructure adapters.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"example.com/ledger/domain/account"
)

// AccountRepository implements account.Repository against a SQLite database.
type AccountRepository struct {
	db *sql.DB
}

// NewAccountRepository wires an AccountRepository to db.
func NewAccountRepository(db *sql.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

// Store persists an Account.
func (r *AccountRepository) Store(ctx context.Context, a *account.Account) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO accounts (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		a.ID, a.Name, a.CreatedAt, a.UpdatedAt)

	return err
}

// Get returns the Account with id, or account.ErrNotFound.
func (r *AccountRepository) Get(ctx context.Context, id string) (*account.Account, error) {
	var a account.Account

	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, created_at, updated_at FROM accounts WHERE id = ?`, id).
		Scan(&a.ID, &a.Name, &a.CreatedAt, &a.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, account.ErrNotFound
	}

	if err != nil {
		return nil, err
	}

	return &a, nil
}

// List returns every Account.
func (r *AccountRepository) List(ctx context.Context) ([]*account.Account, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, created_at, updated_at FROM accounts ORDER BY created_at`)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var out []*account.Account

	for rows.Next() {
		var a account.Account

		if err := rows.Scan(&a.ID, &a.Name, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}

		out = append(out, &a)
	}

	return out, rows.Err()
}

// Delete removes the Account with id.
func (r *AccountRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id)

	return err
}

// Compile-time confirmation the repository satisfies the domain port.
var _ account.Repository = (*AccountRepository)(nil)
```

Three habits make adapters survive contact with real data: translate
`sql.ErrNoRows` into the domain's sentinel rather than leaking `database/sql`,
always `defer rows.Close()` and return `rows.Err()` after the loop, and keep the
SQL in the adapter so the domain package never imports `database/sql`.

## Serve a query route

Routes register in `Register`, which runs **before** any provider's `Boot` — so
`Register` cannot resolve the `"db"` singleton. Resolve it on the way into a
handler instead; the binding is a singleton, so the call is a map lookup, and
`Database()` sits above `Web()` in `app/boot.go`, so the connection is open
before the listener accepts a request. Reorder those two providers and a
request can beat the connection.

```go
// app/provider/routes.go
type Routes struct {
	provider.Base

	app provider.Application
}

func (p *Routes) Register(app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	p.app = app

	e := server.Echo()

	e.GET("/accounts", func(ctx *echo.Context) error {
		service, err := p.accounts()
		if err != nil {
			return err
		}

		list, err := service.List(ctx.Request().Context())
		if err != nil {
			return err
		}

		return ctx.JSON(http.StatusOK, list)
	})

	// hex:routes

	return nil
}

// accounts resolves the connection on every call. The "db" binding is a
// singleton, so this is a map lookup — and it has to happen after the db
// provider's Boot, which is why it is not called from Register.
func (p *Routes) accounts() (*account.Service, error) {
	conn, err := container.Make[*sql.DB](p.app, "db")
	if err != nil {
		return nil, err
	}

	return account.NewService(sqlite.NewAccountRepository(conn)), nil
}
```

Resolving `"db"` in `Register` instead fails the whole boot, which is worth
recognising because the error names the routes provider, not the database:

```text
2026/12/08 12:01:24 FATA boot error="bootstrap: provider: register *provider.Routes: db/provider: connection not yet opened (Boot has not run)"
```

Seed two rows through the same `db` module, then start the server:

```lua
-- seed.lua
local db = require("db")

local _, err = db.exec(
  "INSERT INTO accounts (id, name) VALUES (?, ?)", "acct_1", "Checking")
if err ~= nil then
  error(err)
end

local _, err = db.exec(
  "INSERT INTO accounts (id, name) VALUES (?, ?)", "acct_2", "Savings")
if err ~= nil then
  error(err)
end

print("seeded 2 accounts")
```

```bash
go run . run seed.lua
```

```text
2026/12/08 12:04:30 INFO db/provider: ready driver=sqlite
seeded 2 accounts
```

```bash
go run . serve
```

```text
2026/12/08 12:04:31 INFO db/provider: ready driver=sqlite
2026/12/08 12:04:31 INFO web: serving (press Ctrl+C to stop)
```

```bash
curl -s http://localhost:8080/accounts
```

```text
[{"ID":"acct_1","Name":"Checking","CreatedAt":"2026-12-08T17:04:30Z","UpdatedAt":"2026-12-08T17:04:30Z"},{"ID":"acct_2","Name":"Savings","CreatedAt":"2026-12-08T17:04:30Z","UpdatedAt":"2026-12-08T17:04:30Z"}]
```

The JSON field names are the Go field names because `Account` carries no struct
tags; add `json:"…"` tags if the wire format matters. A handler that returns a
plain error and no HTTP status produces Echo's `500`, which is why the domain's
sentinel errors are worth mapping with `hex/errors`' `HTTPStatus` when the route
grows a `GET /accounts/:id`.

## Run migrations by hand

Boot always migrates to the newest version, so a plain `migrate` command mostly
matters for stepping and rolling back. Generate one and implement it against the
same embedded fileset:

```bash
hex make command migrate
```

```text
→ /path/to/ledger/app/command/migrate.go
→ /path/to/ledger/app/command/root.go (added Migrate)
```

```go
package command

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/db/sqlite"

	"example.com/ledger/database"
)

// Migrate returns the `migrate` command. Boot already applies every pending
// migration through the database provider's Migrator; this command exposes the
// same embedded fileset for stepping and rolling back by hand.
func Migrate(app *hex.App) *cobra.Command {
	var (
		down  bool
		steps int
	)

	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Apply, step, or roll back database migrations",
		RunE: func(cmd *cobra.Command, args []string) error {
			conn, err := container.Make[*sql.DB](app, "db")
			if err != nil {
				return err
			}

			switch {
			case steps != 0:
				err = sqlite.MigrateSteps(conn, database.Migrations, database.MigrationsDir, steps)
			case down:
				err = sqlite.MigrateDown(conn, database.Migrations, database.MigrationsDir)
			default:
				err = sqlite.Migrate(conn, database.Migrations, database.MigrationsDir)
			}

			if err != nil {
				return err
			}

			version, dirty, err := version(conn)
			if err != nil {
				return err
			}

			fmt.Printf("schema version %d (dirty: %t)\n", version, dirty)

			return nil
		},
	}

	cmd.Flags().BoolVar(&down, "down", false, "roll back every applied migration")
	cmd.Flags().IntVar(&steps, "steps", 0, "move n migrations: positive up, negative down")

	return cmd
}

func version(conn *sql.DB) (int64, bool, error) {
	var (
		version int64
		dirty   bool
	)

	err := conn.QueryRow(`SELECT version, dirty FROM schema_migrations`).Scan(&version, &dirty)
	if errors.Is(err, sql.ErrNoRows) {
		return -1, false, nil
	}

	return version, dirty, err
}
```

`--steps` is `MigrateSteps`: positive moves up, negative moves down, and the
sign is the only difference. `--down` is `MigrateDown`, which rolls back every
applied migration. Each command boots first (which migrates to the newest
version) and only then applies its flag:

```bash
go run . migrate
```

```text
2026/12/08 12:04:55 INFO db/provider: ready driver=sqlite
schema version 20261208170418 (dirty: false)
```

```bash
go run . migrate --steps -1
```

```text
2026/12/08 12:04:55 INFO db/provider: ready driver=sqlite
schema version 0 (dirty: false)
```

One step back from the newest migration lands on the empty `init` pair, so the
`accounts` table is gone and version `0` remains applied. A full rollback goes
further:

```bash
go run . migrate --down
```

```text
2026/12/08 12:04:55 INFO db/provider: ready driver=sqlite
schema version -1 (dirty: false)
```

Version `-1` is golang-migrate's "nothing applied" state. The next boot
migrates everything again, because the provider's `Migrator` runs on every
Bootstrap:

```bash
go run . migrate
```

```text
2026/12/08 12:04:55 INFO db/provider: ready driver=sqlite
schema version 20261208170418 (dirty: false)
```

Note what that means for a command: `go run . migrate --steps -1` first boots
(which migrates to the newest version) and only then steps back one. Do not use
a boot-migrating app to roll back a production deploy; run the steps from a
process whose provider has no `Migrator`, or accept that the next boot re-applies.

Stepping past either end is an error, not a silent no-op: `--steps 1` at the
newest version exits with `error: sqlite: migrate steps 1: file does not exist`,
and asking for more down-steps than there are applied migrations exits with
`error: sqlite: migrate steps -3: limit 1 short`. `Migrate` and `MigrateDown`,
by contrast, are idempotent — they return `nil` when there is nothing to do.

## Test against SQLite

The adapter is ordinary Go over `database/sql`, so its test needs a real
database and no HTTP server. `hextest.NewSQLiteDB` opens a throwaway file in
`t.TempDir()`, runs the app's embedded raw SQL migrations against it, optionally
seeds through app-owned code, and closes and deletes it when the test ends:

```go
package sqlite_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/jordanbrauer/hex/hextest"

	"example.com/ledger/database"
	"example.com/ledger/domain/account"
	"example.com/ledger/infrastructure/sqlite"
)

// newDB opens a migrated throwaway SQLite database and closes it when the
// test ends.
func newDB(t *testing.T) *sql.DB {
	t.Helper()

	return hextest.NewSQLiteDB(t, hextest.SQLiteOptions{
		Migrations:    database.Migrations,
		MigrationsDir: database.MigrationsDir,
	})
}

func TestAccountRepository_storesAndListsAccounts(t *testing.T) {
	repo := sqlite.NewAccountRepository(newDB(t))
	ctx := t.Context()

	if err := repo.Store(ctx, account.New("acct_1", "Checking")); err != nil {
		t.Fatalf("store: %v", err)
	}

	found, err := repo.Get(ctx, "acct_1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}

	if found.Name != "Checking" {
		t.Fatalf("got name %q, want %q", found.Name, "Checking")
	}

	all, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if len(all) != 1 {
		t.Fatalf("got %d accounts, want 1", len(all))
	}
}

func TestAccountRepository_reportsAMissingAccount(t *testing.T) {
	repo := sqlite.NewAccountRepository(newDB(t))

	if _, err := repo.Get(t.Context(), "nope"); !errors.Is(err, account.ErrNotFound) {
		t.Fatalf("got %v, want account.ErrNotFound", err)
	}
}
```

```bash
go test -v ./infrastructure/sqlite
```

```text
=== RUN   TestAccountRepository_storesAndListsAccounts
--- PASS: TestAccountRepository_storesAndListsAccounts (0.00s)
=== RUN   TestAccountRepository_reportsAMissingAccount
--- PASS: TestAccountRepository_reportsAMissingAccount (0.00s)
PASS
ok  	example.com/ledger/infrastructure/sqlite	0.165s
```

The harness registers the SQLite driver through `hex/db/sqlite` and owns the
connection lifetime; no alias or blank import is needed in the test. It uses one
connection against a temp-dir file, so tests are isolated and safe to run in
parallel with no shared schema state.

Two properties make this test worth having: it runs the *real* migrations, so a
migration and an adapter that disagree fail here rather than in production, and
it uses a file in `t.TempDir()`, so `go test ./...` needs no fixture, no server,
and no manual cleanup. Use `hextest.NewSQLiteDB`'s `Seed` callback to invoke the
app's `database/seeders` and `database/factories` code directly against the
migrated connection; see [[App in tests]] for the options.

The whole suite, for reference:

```bash
go test ./...
```

```text
?   	example.com/ledger	[no test files]
...
ok  	example.com/ledger/infrastructure/sqlite	0.164s
```

## Seed with factories and seeders

Seed data follows the same app-owned rule as the model and its adapter: it is
ordinary Go in `database/factories` and `database/seeders`, not a framework
runtime package. `examples/widgets/database` is the runnable reference.

A **factory** is a concrete typed builder for one model:

```go
factory := factories.NewWidgetFactory(repo, factories.WithWidgetSeed(42))

made := factory.Count(2).Draft().Make()          // unpersisted widget values
created, err := factory.Published().Create(ctx)  // persisted via widget.Repository
```

- `Definition()` returns generated field defaults using a seeded
  `*gofakeit.Faker` (`github.com/brianvoe/gofakeit/v7`). The factory owns the
  faker and a default seed so output is deterministic; `WithWidgetSeed(seed)`
  picks another seed and `WithWidgetFaker(faker)` supplies a prebuilt faker.
- `State(mutators...)` and named states (`Draft()`, `Published()`) run after
  `Definition()` and override any generated field. Explicit values (including an
  explicit `ID` or timestamp) win; `Make()` only fills an empty `ID` from the
  factory's unique sequence (`widget-<seed>-<n>`) and zero timestamps with the
  current UTC time. The sequence is per factory instance: repeated runs or
  separate factories with the same seed against a persistent database reuse
  IDs, so pass a distinct `WithWidgetSeed` or explicit IDs for persistent data.
- `Count(n)` configures how many values `Make()` builds. `Create(ctx)` persists
  the same values through the model's domain repository port (or an injected
  create func via `WithWidgetCreate`).

`hex make factory <name> [--model=<model>]` generates this factory shape under
`database/factories`, and `hex make seeder <name>` generates a seeder under
`database/seeders` and registers it in `DatabaseSeeder`. `hex init` scaffolds
`database/seeders/database_seeder.go` and the `seed` command; no framework
runtime package is involved.

A **seeder** is a concrete app-owned type with a `Run(ctx, deps)` entry point
that writes through repositories and factories, never raw ad-hoc SQL:

```go
// database/seeders/widget_seeder.go
func (WidgetSeeder) Run(ctx context.Context, deps Deps) error {
	factory := factories.NewWidgetFactory(deps.Widgets)

	if _, err := factory.Count(2).Draft().Create(ctx); err != nil {
		return fmt.Errorf("widget seeder: %w", err)
	}

	if _, err := factory.Count(1).Published().Create(ctx); err != nil {
		return fmt.Errorf("widget seeder: published widget: %w", err)
	}

	return nil
}
```

`DatabaseSeeder.Run(ctx, deps)` composes child seeders explicitly, mirroring
Laravel's `DatabaseSeeder`. The app's `seed` command is wired above the
`// hex:commands` marker in `app/command/root.go`; Bootstrap has already opened
the database and run migrations before commands execute, then `seed` resolves
the repository binding from the container and runs `DatabaseSeeder`:

```bash
cd examples/widgets
go run . seed
```

`examples/widgets` uses `:memory:` SQLite, which is process-local: `go run . seed`
exercises `DatabaseSeeder` and exits with its rows, and a separate
`go run . serve` starts from an empty migrated database. Use a persistent file
DSN (for example `database.dsn = "./data/widgets.db"`) when seeded rows must
survive between processes.

Booting never seeds automatically — seeding is an explicit command, never a
provider Boot side effect. Tests and fixtures invoke the same factories and
seeders directly against their throwaway migrated database — either from a
callback passed to `hextest.NewSQLiteDB`'s `Seed` option or immediately after
creating the connection — so there is no separate test-only fixture copy and
seeded data stays deterministic through the factory seed. The reference tests in
`examples/widgets` cover the factory operations, seeder composition, and the
wired `seed` command.

## Test against Postgres

Postgres needs a server, so the convention is to keep those tests out of the
default gate and run them on demand. The framework's own suite
(`db/postgres/migrate_integration_test.go`) is the reference implementation:

- **Build tag.** The file starts with `//go:build integration` in package
  `postgres_test`, so `go test ./...` neither compiles nor runs it.
- **DSN gate.** The suite reads `HEX_TEST_POSTGRES_DSN` and skips cleanly when it
  is unset, so a laptop without a server still gets a green run. A gate in the
  same shape:

  ```go
  //go:build integration

  package postgres_test

  import (
  	"os"
  	"testing"
  )

  // testDSN returns the Postgres DSN the suite runs against, or skips the test.
  func testDSN(t *testing.T) string {
  	t.Helper()

  	dsn := os.Getenv("HEX_TEST_POSTGRES_DSN")
  	if dsn == "" {
  		t.Skip("set HEX_TEST_POSTGRES_DSN to run the Postgres suite")
  	}

  	return dsn
  }
  ```

  The framework's own helper carries the same gate inside `testDatabase`, with a
  skip message that names the two recipes.

- **A database per test.** The role in the DSN needs `CREATE DATABASE`: each test
  creates a uniquely named database over a maintenance connection, drops it in
  `t.Cleanup`, and can therefore run with `t.Parallel` — no shared schema state,
  no truncation, no ordering.
- **Fixtures as files.** Migrations and catalog queries live as real `.sql`
  files under `testdata/`, embedded with `//go:embed`. No SQL string literals in
  Go.
- **A pinned fixture.** `compose.yaml` runs `postgres:17-alpine` with a
  healthcheck on host port 5433 — off 5432 so it cannot collide with a
  developer's own server:

  ```yaml
  services:
    postgres:
      image: postgres:17-alpine
      environment:
        POSTGRES_USER: postgres
        POSTGRES_PASSWORD: postgres
        POSTGRES_DB: postgres
      ports:
        - "5433:5432"
      healthcheck:
        test: ["CMD-SHELL", "pg_isready -U postgres -d postgres"]
        interval: 2s
        timeout: 5s
        retries: 15
  ```

- **A recipe.** `just test-integration` defaults `HEX_TEST_POSTGRES_DSN` to that
  fixture and runs `go test -race -tags=integration ./...`. Everything upstream
  of it:

  ```bash
  just postgres-up        # docker compose up -d --wait postgres
  just test-integration   # HEX_TEST_POSTGRES_DSN defaulted to the fixture
  just postgres-down      # docker compose down --volumes
  ```

- **A CI job.** CI starts the same pinned image as a service container and runs
  the same recipe, and its `qa` job runs `go vet -tags=integration ./...` so
  tagged code cannot rot between runs. Add that vet command to your own gate if
  you copy the pattern.

[[Database]] documents the full suite, including how the framework provisions and
drops its per-test databases.

## Know the pitfalls

- **An explicit DSN's directory must exist.** A SQLite scaffold's empty
  `database.dsn` resolves to the OS per-user state directory, which Boot creates
  on first run. If you set an explicit path instead, create its parent
  directory: SQLite does not, so Bootstrap fails with `unable to open database
  file (14)`. Postgres shifts the same problem to the server: the database in
  the DSN must exist.
- **One process should own migrations.** Bootstrap migrates on every boot.
  Against Postgres a second replica blocks: the driver takes a
  `pg_advisory_lock` and waits for the first to finish, then sees no changes. A
  driver without a cross-process lock — SQLite across processes is one — can
  apply the same migration twice. Run migrations once — a release step, a job,
  or a single booting process — before scaling out.
- **A failed migration leaves the version dirty.** A syntax error in a migration
  stops Bootstrap:

  ```text
  2026/12/08 12:03:48 FATA boot
    error=
    │ bootstrap: provider: boot *provider.Provider: db/provider: migrate: sqlite: migrate up: SQL logic error: near ";": syntax error (1) in line 0: CREATE TABLE broken (;

  exit status 1
  ```

  Fixing the file is not enough; every later attempt refuses to run while the
  version row is dirty, even after the offending file is deleted:

  ```text
  2026/12/08 12:03:50 FATA boot error="bootstrap: provider: boot *provider.Provider: db/provider: migrate: sqlite: migrate up: Dirty database version 20261208180000. Fix and force version."
  ```

  Recover by repairing the schema by hand and forcing the version with
  golang-migrate's `migrate force <version>`, or, in development, delete the
  database file (for example the per-user default) and let Boot rebuild it.
  hex ships no repair command.
- **Down files and step signs are the rollback path.** `MigrateDown` runs every
  Down file from newest to oldest; `MigrateSteps(n)` moves exactly `n`. Both are
  only as correct as the Down SQL you wrote, and neither can undo data loss.
- **Drivers are the application's import.** `hex/db` registers no driver, so a
  binary that imports only it fails at `sql.Open` with `unknown driver` however
  correct `database.toml` is. `hex/db/sqlite` and `hex/db/postgres` register
  their driver transitively through golang-migrate's dialect packages (ADR-0004),
  which is why a scaffold boots even if the blank import is deleted — but the
  dependency should be explicit, not borrowed from a migration package.
- **Postgres migrations lease one connection per call.** golang-migrate's
  Postgres driver normally leases a connection in `WithInstance` and closes your
  `*sql.DB` along with it. hex instead leases one connection with `sqldb.Conn`,
  initializes the driver with `WithConnection`, and closes the migrator before
  returning, so the connection goes back to the pool and your `*sql.DB` stays
  open. A `max_open_conns = 1` pool can run repeated migration calls without
  deadlocking.
- **SQLite is one writer.** Keep `max_open_conns = 1` as scaffolded, or put
  `_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)` in the DSN so
  contention waits instead of failing with `SQLITE_BUSY`.
- **A driver outside the enum needs code.** `database.driver` is a CUE enum
  (`"sqlite" | "postgres"`), so a third driver needs its own blank import and
  the framework schema out of the sources stack; see [[Configuration]].

## Where to go next

- [[Database]] — `db.Open`, pooling, pragmas, the migration API, and the full
  Postgres suite.
- [[Model]] and [[Build a model-first app]] — the model/action layer,
  hexagonal ports, and projections over `hex make model`.
- [[Configuration]] — `database.*`, CUE validation, and the layering order.
- [[Configure environments and secrets]] — keep the DSN and credentials in the
  environment, not in `config/database.toml`.
- [[Providers]] — the Register → Boot → Shutdown contract behind the database
  provider.
- [[Queue jobs]] — the other package that persists work against the same
  connection, once a request is too slow to do it inline.
- [[App in tests]] and [[Web testing]] — boot a whole app around this
  repository, or drive it over HTTP.
- `examples/parity/` — canonical typical-app fixture with embedded migrations,
  SQLite repositories over `modelsql`, factories, and seeders.
- [[hex make]] and [[hex init]] — every generator flag, including
  `--dialect` for adapters.
- [Guides](/guides/) — the rest of the task-oriented walkthroughs, including
  the testing and deployment guides.
