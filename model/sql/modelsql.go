// Package modelsql implements model.Query[T] over database/sql and goqu for
// SQL-backed model repository adapters.
//
// A Builder[T] reflects and caches the model's ModelSchema once, maps canonical
// model field names to their db columns, and hands out fresh chainable
// model.Query[T] values from Query. Filters, ordering, paging, counts, and page
// totals all execute as parameterized SQL; reads automatically join the active
// model transaction when ctx carries a SQL-backed model.Transaction.
//
// Use modelsql from infrastructure adapters that implement a domain
// repository port's Query(ctx) method. Like model/http, the package is
// package-only: adapters import it, and hex/model core stays SQL-free.
package modelsql

import (
	"context"
	"database/sql"
	"strings"

	"github.com/doug-martin/goqu/v9"
	// Register goqu's SQLite and Postgres query dialects.
	_ "github.com/doug-martin/goqu/v9/dialect/postgres"
	_ "github.com/doug-martin/goqu/v9/dialect/sqlite3"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// Dialect names a supported SQL backend.
type Dialect string

const (
	// SQLite is the SQLite dialect.
	SQLite Dialect = "sqlite"

	// Postgres is the PostgreSQL dialect.
	Postgres Dialect = "postgres"
)

// Options configures a SQL query Builder.
type Options struct {
	// Dialect selects the goqu SQL dialect. Empty defaults to SQLite.
	Dialect Dialect

	// Table overrides the model schema's default table name. Empty uses the
	// schema's table, including any model.WithTable override.
	Table string
}

// ParseDialect normalizes a configured driver or dialect name into a supported
// Dialect. Empty defaults to SQLite. Unknown names return an invalid-argument
// error.
func ParseDialect(raw string) (Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "sqlite":
		return SQLite, nil
	case "postgres":
		return Postgres, nil
	default:
		return "", errors.Newf(errors.CodeInvalidArgument,
			"modelsql: unsupported dialect %q (want sqlite or postgres)", raw)
	}
}

func goquDialect(dialect Dialect) string {
	if dialect == Postgres {
		return "postgres"
	}

	return "sqlite3"
}

// Builder is the reusable SQL read-builder factory for model T. It caches the
// reflected ModelSchema and db-tag table/column mapping once at construction;
// reuse one Builder per adapter instead of constructing one per query.
type Builder[T any] struct {
	db       *sql.DB
	qb       goqu.DialectWrapper
	schema   *model.ModelSchema
	schemas  *model.SchemaCache
	table    string
	columns  []columnMapping
	byName   map[string]columnMapping
	selected []any
}

// New returns a Builder for model T over db. It performs no I/O; schema and
// column mapping errors, a nil database, or an unsupported dialect fail here.
func New[T any](db *sql.DB, opts Options) (*Builder[T], error) {
	if db == nil {
		return nil, errors.New(errors.CodeInvalidArgument, "modelsql: database is required")
	}

	dialect, err := ParseDialect(string(opts.Dialect))
	if err != nil {
		return nil, err
	}

	schema, err := model.Define[T]().Schema()
	if err != nil {
		return nil, errors.Newf(errors.CodeInvalidArgument, "modelsql: model schema: %v", err)
	}

	table := schema.Table()
	if opts.Table != "" {
		if !validTableName(opts.Table) {
			return nil, errors.Newf(errors.CodeInvalidArgument,
				"modelsql: invalid table override %q (want snake_case)", opts.Table)
		}

		table = opts.Table
	}

	columns, byName, err := mapColumns(schema)
	if err != nil {
		return nil, err
	}

	b := &Builder[T]{
		db:      db,
		qb:      goqu.Dialect(goquDialect(dialect)),
		schema:  schema,
		schemas: model.NewSchemaCache(),
		table:   table,
		columns: columns,
		byName:  byName,
	}
	b.selected = make([]any, len(columns))
	for i, column := range columns {
		b.selected[i] = column.dbColumn
	}

	return b, nil
}

// Query returns a fresh model.Query[T] bound to ctx. The returned builder is
// independent of other queries created by the same Builder.
func (b *Builder[T]) Query(ctx context.Context) model.Query[T] {
	return &query[T]{builder: b, ctx: ctx}
}

func validTableName(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}

	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}

		return false
	}

	return true
}

// Transaction is a model.Transaction that exposes its underlying *sql.Tx so
// modelsql can route reads through the active transaction bound to a context.
type Transaction interface {
	model.Transaction
	// SQLTx returns the transaction's *sql.Tx, or nil when it has none.
	SQLTx() *sql.Tx
}

// Tx adapts a *sql.Tx to model.Transaction and modelsql.Transaction. SQL
// adapters return one from Begin so both reads and writes join the same
// connection for the action pipeline's transaction.
type Tx struct {
	tx *sql.Tx
}

// NewTx wraps tx as a modelsql SQL transaction. A nil tx produces an unusable
// transaction whose Commit reports an error and whose SQLTx returns nil.
func NewTx(tx *sql.Tx) *Tx {
	return &Tx{tx: tx}
}

// SQLTx returns the wrapped *sql.Tx.
func (t *Tx) SQLTx() *sql.Tx {
	if t == nil {
		return nil
	}

	return t.tx
}

// Commit flushes the transaction's work and closes it.
func (t *Tx) Commit(context.Context) error {
	if t == nil || t.tx == nil {
		return errors.New(errors.CodeInvalidArgument, "modelsql: nil SQL transaction")
	}

	return t.tx.Commit()
}

// Rollback discards the transaction's work and closes it. Rolling back an
// already closed transaction is a no-op, as model.Transaction requires.
func (t *Tx) Rollback(context.Context) error {
	if t == nil || t.tx == nil {
		return nil
	}

	err := t.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}

	return err
}

var (
	_ model.Transaction  = (*Tx)(nil)
	_ Transaction        = (*Tx)(nil)
	_ model.Querier[any] = (*Builder[any])(nil)
)
