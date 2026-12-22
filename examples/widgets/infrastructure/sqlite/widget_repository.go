// Package sqlite holds SQLite-backed infrastructure adapters.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/sql"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

// WidgetRepository implements widget.Repository against a SQLite database.
// Reads delegate to modelsql, writes use the model's db tags, and the
// repository implements model.Transactor so write actions and their reads
// share one SQL transaction.
type WidgetRepository struct {
	db    *sql.DB
	reads *modelsql.Builder[widget.Widget]
}

// NewWidgetRepository wires a WidgetRepository to db.
func NewWidgetRepository(db *sql.DB) (*WidgetRepository, error) {
	reads, err := modelsql.New[widget.Widget](db, modelsql.Options{Dialect: modelsql.SQLite})
	if err != nil {
		return nil, err
	}

	return &WidgetRepository{db: db, reads: reads}, nil
}

// Query returns a fresh Widget read builder bound to ctx. Reads join any
// active model transaction bound to ctx.
func (r *WidgetRepository) Query(ctx context.Context) model.Query[widget.Widget] {
	return r.reads.Query(ctx)
}

type widgetExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (r *WidgetRepository) conn(ctx context.Context) (widgetExecer, error) {
	if active, ok := model.TransactionFromContext(ctx); ok {
		tx, ok := active.(modelsql.Transaction)
		if !ok {
			return nil, fmt.Errorf("sqlite: unexpected transaction type %T", active)
		}

		sqlTx := tx.SQLTx()
		if sqlTx == nil {
			return nil, fmt.Errorf("sqlite: active transaction has no SQL connection")
		}

		return sqlTx, nil
	}

	return r.db, nil
}

// Begin opens a SQL transaction and returns a modelsql transaction so writes
// and reads in the action pipeline join the same connection.
func (r *WidgetRepository) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ctx, nil, err
	}

	return ctx, modelsql.NewTx(tx), nil
}

// Create inserts input and returns it.
func (r *WidgetRepository) Create(ctx context.Context, input widget.Widget) (widget.Widget, error) {
	conn, err := r.conn(ctx)
	if err != nil {
		return widget.Widget{}, err
	}

	_, err = conn.ExecContext(ctx, "INSERT INTO widgets (id, name, price_cents, status, secret, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		input.ID, input.Name, input.PriceCents, input.Status, input.Secret, input.CreatedAt, input.UpdatedAt)
	if err != nil {
		return widget.Widget{}, err
	}

	return input, nil
}

// Update rewrites the row with id from input while preserving created_at. It
// returns the persisted row from modelsql.
func (r *WidgetRepository) Update(ctx context.Context, id string, input widget.Widget) (widget.Widget, error) {
	conn, err := r.conn(ctx)
	if err != nil {
		return widget.Widget{}, err
	}

	result, err := conn.ExecContext(ctx, "UPDATE widgets SET name = ?, price_cents = ?, status = ?, secret = ?, updated_at = ? WHERE id = ?",
		input.Name, input.PriceCents, input.Status, input.Secret, input.UpdatedAt, id)
	if err != nil {
		return widget.Widget{}, err
	}

	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return widget.Widget{}, widget.ErrNotFound
	}

	return r.Query(ctx).WhereEq("id", id).First()
}

// Delete removes the Widget with id.
func (r *WidgetRepository) Delete(ctx context.Context, id string) error {
	conn, err := r.conn(ctx)
	if err != nil {
		return err
	}

	result, err := conn.ExecContext(ctx, "DELETE FROM widgets WHERE id = ?", id)
	if err != nil {
		return err
	}

	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return widget.ErrNotFound
	}

	return nil
}

// Compile-time confirmation the SQL adapter satisfies the domain port and the
// transactional capability.
var (
	_ widget.Repository = (*WidgetRepository)(nil)
	_ model.Transactor  = (*WidgetRepository)(nil)
)
