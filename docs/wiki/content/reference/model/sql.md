---
title: Model SQL read builder
summary: "The SQL implementation of model.Query[T]: map a ModelSchema to db-tagged columns, run filtered and sorted reads, eager-load relations, and join active model transactions with modelsql."
aliases: [modelsql, hex/model/sql, model sql, model sql read builder, model query builder, sql read builder]
tags: [reference, model, database, sql]
owner: "@jordanbrauer"
verified_until: 2027-06-22
infobox:
  package name: "`hex/model/sql` (`modelsql`)"
  related: "[[Model]], [[Database]], [[Database and migrations]], [[Model HTTP and OpenAPI]], [[Model authorization]]"
---

# Model SQL read builder

`hex/model/sql` (package `modelsql`) is the SQL-backed implementation of
`model.Query[T]`. It reads the cached `ModelSchema`, maps persisted fields to
their `db` columns, builds parameterized `SELECT` queries for SQLite or
Postgres through `database/sql` and `goqu/v9`, and eager-loads declared
relations. `hex/model` stays SQL-free: domain packages depend only on
`model.Query[T]`, while repository adapters depend on `modelsql`.

The package is package-only. It has no service provider, config namespace, or
background goroutines, and `modelsql.New` performs no I/O. You construct one
`*modelsql.Builder[T]` per model inside the repository adapter and reuse it.

## When to use it

- A SQL repository adapter implements `Query(ctx) model.Query[T]` over a
  SQLite or Postgres `*sql.DB`.
- A read needs validated filters, ordering, limit/offset, or
  `model.Page[T]` pagination without hand-writing SQL for every query.
- A read needs batched `belongs_to`, `has_many`, or `many_to_many` eager
  loading, including nested dotted includes.
- Read queries must join the write transaction opened by the model dispatcher.

Do not import `modelsql` from a domain package or expose its builder through an
action input; callers depend on `model.Query[T]` only. It is a read adapter,
not a migration tool, unit-of-work framework, or write layer — `Create`,
`Update`, and `Delete` remain adapter-written SQL. See [[Model]] for the
transport-neutral read contract and [[Database and migrations]] for adapters and
migrations.

## Construction

```go
package sqlite

import (
	"context"
	"database/sql"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/sql"
)

type Repository struct {
	db    *sql.DB
	reads *modelsql.Builder[Widget]
}

func NewRepository(db *sql.DB) (*Repository, error) {
	reads, err := modelsql.New[Widget](db, modelsql.Options{
		Dialect: modelsql.SQLite,
		Table:   "widgets",
	})
	if err != nil {
		return nil, err
	}

	return &Repository{db: db, reads: reads}, nil
}

func (r *Repository) Query(ctx context.Context) model.Query[Widget] {
	return r.reads.Query(ctx)
}
```

`New[T]` reflects the model with `model.Define[T]()` and caches the schema and
column mapping on the builder. It fails immediately for a nil database, an
unsupported dialect, a table override that is not lowercase snake_case, a schema
error, or a model with no persisted `db`-visible columns.

| Option | Default | Meaning |
|---|---|---|
| `Dialect` | `Dialect("")` → SQLite | `modelsql.SQLite` or `modelsql.Postgres`. Use `ParseDialect` to validate a config/driver string. |
| `Table` | schema's plural snake_case table | Overrides the table name. Pass the same name when the model definition uses `model.WithTable`, because `modelsql.New` reflects the type without registration options. |

`ParseDialect(raw string) (Dialect, error)` trims and lowercases its input;
empty input defaults to SQLite, and any value other than `sqlite` or `postgres`
returns an `invalid_argument` error.

### Columns and tags

The builder uses the same `db` tags as the model schema:

- Persisted, surface-visible fields with a `db` tag (or default snake_case `db`
  name) are selected and scanned.
- `db:"-"` hides a column; `model:"transient"` fields are never selected.
- Embedded structs and pointer fields are flattened; nullable columns scan into
  pointer fields, and nil embedded struct pointers are allocated on scan.
- Relation fields are not columns — load them with `With`.

Query methods take **canonical snake_case model field names**, not Go field
names or database column names. A field declared

```go
Name string `db:"display_name"`
```

is filtered with `WhereEq("name", "Ada")`; the builder resolves `name` to the
`display_name` column. The generic surface `query` allowlist tag does not gate
`modelsql`: any persisted, db-mapped field can be filtered or sorted here.

## Querying

```go
repo, err := NewRepository(db)
if err != nil {
	return err
}

page, err := repo.Query(ctx).
	WhereEq("status", "draft").
	WhereIn("owner_id", "o1", "o2").
	OrderByDesc("score").
	OrderBy("id").
	With("owner").
	Paginate(25, 0)
if err != nil {
	return err
}
```

| Builder method | Meaning |
|---|---|
| `WhereEq(name, value)` | `=` comparison. |
| `WhereNe(name, value)` | `<>` comparison. |
| `WhereGt`, `WhereGe`, `WhereLt`, `WhereLe` | Ordered comparisons. |
| `WhereIn(name, values...)` | `IN`; an empty value list compiles to an always-false predicate (`1 = 0`), not an error. |
| `WhereNotNull(name)`, `WhereNull(name)` | Null checks. |
| `OrderBy(name)`, `OrderByDesc(name)` | Append one sort column. |
| `Latest(columns...)` | Descending sort; defaults to `created_at` when called with no columns. |
| `With(relations...)` | Append eager-load include paths. |
| `Limit(limit)`, `Offset(offset)` | Window bounds; negative values fail at the terminal with `invalid_argument`. `Offset` works with or without an explicit `Limit`. |

| Terminal | Meaning |
|---|---|
| `Get()` | Returns all matching rows, or an empty non-nil slice when none match. |
| `First()` | Returns the first matching row; no row returns a `not_found` error. |
| `Paginate(limit, offset)` | Normalizes the window (`model.NormalizePage`: default limit 20, max 100, non-negative offset), then returns `model.Page[T]{Items, Total, Limit, Offset}` from a count query and a fetch query. |
| `Count()` | Returns the number of matching rows. |

Builder calls clone the query; a `model.Query[T]` value is immutable and safe to
reuse. Column and relation validation happens when a terminal compiles the
query, before any SQL is sent. `Limit(0)` returns no rows. Parameters are
dialect placeholders (`?` for SQLite, `$n` for Postgres).

## Eager loading

`With` accepts declared relation names and dotted paths such as
`With("comments.author")`:

- `belongs_to` and `has_many` load related rows in one batch query for all
  fetched parents, using the relation's explicit key or the conventional
  `<owner>_id` column.
- `many_to_many` resolves through the pivot table (`<singular-owner>_id` and
  `<singular-target>_id` by default, or the explicit pivot in the relation tag).
- Shared prefixes in a dotted path are loaded once per level; nested target
  relations recurse after their parent batch.

There are no per-row N+1 loads. Relation loading runs on the same connection or
active SQL transaction as the root read and populates ordinary relation fields,
pointer fields, slices, and flattened embedded fields. Unknown relations,
malformed paths, non-relation fields, and relation keys without a persisted
mapping fail with `invalid_argument` before any relation SQL.

## Transactions

```go
func (r *Repository) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ctx, nil, err
	}

	return ctx, modelsql.NewTx(tx), nil
}
```

`modelsql.Tx` wraps a caller-owned `*sql.Tx` and implements both
`model.Transaction` and `modelsql.Transaction` (`SQLTx() *sql.Tx`). Return it
from the repository's `Begin`; the dispatcher binds it to the context, and any
read issued with that context joins the transaction. A context carrying a
non-SQL `model.Transaction` fails with `invalid_argument` instead of silently
using another connection.

`Tx.Commit` commits and closes the SQL transaction. `Tx.Rollback` is a no-op
for a nil transaction and treats `sql.ErrTxDone` as success so rollback after a
failed commit stays idempotent. The adapter owns transaction boundaries; the
builder never commits or rolls back.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Dialect` | `type Dialect string` | `SQLite` (`"sqlite"`) and `Postgres` (`"postgres"`). |
| `Options` | `type Options struct` | `Dialect Dialect`, `Table string`. |
| `ParseDialect` | `func ParseDialect(raw string) (Dialect, error)` | Empty defaults to SQLite; unsupported names return `invalid_argument`. |
| `Builder[T]` | `type Builder[T any] struct` | Cached schema and column mapping; safe for concurrent reads. |
| `New` | `func New[T any](db *sql.DB, opts Options) (*Builder[T], error)` | Validate schema, dialect, table override, and column mapping. |
| `Builder.Query` | `func (b *Builder[T]) Query(ctx context.Context) model.Query[T]` | Returns a fresh query bound to `ctx` (nil uses `context.Background()`). |
| `Transaction` | `type Transaction interface` | Embeds `model.Transaction` and adds `SQLTx() *sql.Tx`. |
| `Tx` | `type Tx struct` | Model transaction adapter over `*sql.Tx`. |
| `NewTx` | `func NewTx(tx *sql.Tx) *Tx` | Wraps a caller-owned SQL transaction. |
| `Tx.SQLTx`, `Tx.Commit`, `Tx.Rollback` | `func (t *Tx) ...` | Escape hatch, commit, idempotent rollback. |

## Failure modes

| Situation | Result |
|---|---|
| Nil `*sql.DB` | `invalid_argument`: `modelsql: database is required`. |
| Unsupported dialect | `invalid_argument` naming the value and the two supported dialects. |
| Table override not lowercase snake_case | `invalid_argument` naming the override. |
| Model with no persisted `db`-visible fields | Construction error naming the model. |
| Unknown, transient, relation, or unmapped filter/sort column | Terminal returns `invalid_argument`; no SQL runs. |
| Unknown, malformed, or non-relation include | Terminal returns `invalid_argument`; no SQL runs. |
| Negative `Limit` or `Offset` | Terminal returns `invalid_argument`. |
| `First` matches no row | `not_found` error with model context. |
| Context carries a non-SQL model transaction | `invalid_argument`: active model transaction is not SQL-backed. |
| Commit on a nil `Tx` | `invalid_argument`: nil SQL transaction. |
| Rollback on a nil or already-closed `Tx` | No error. |
| Database, scan, or query build failure | Wrapped error naming the operation and model; `errors.Is` / `CodeOf` still see the underlying cause where present. |

Returned query values and slices are owned by the caller; the builder does not
close the `*sql.DB`, rows, or transactions it uses. `Builder[T]` is immutable
after `New` and may be shared across goroutines; a query value is independent
once created. One builder maps one model type and dialect.

## References

- GoDoc: [`hex/model/sql`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/sql)
- Contract: [[Model]] (`model.Query[T]`, `model.Page[T]`, `model.Transactor`)
- Related: [[Database]], [[Database and migrations]], [[hex make]],
  [[Model HTTP and OpenAPI]]
- Tests: `model/sql/modelsql_test.go`, `model/sql/relations_test.go`
  (fixtures under `model/sql/testdata/`)
- Example: `examples/parity/infrastructure/sqlite/repository.go` (SQLite
  repository with transactions and eager-loaded tasks);
  `examples/widgets/infrastructure/sqlite/widget_repository.go`
