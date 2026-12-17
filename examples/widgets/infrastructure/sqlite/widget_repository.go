// Package sqlite holds SQLite-backed infrastructure adapters.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/jordanbrauer/hex/model"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

// WidgetRepository implements widget.Repository against a SQLite database.
// Columns map model fields through their db tags. It also implements
// model.Transactor so the action dispatcher runs write actions inside a real
// SQL transaction.
type WidgetRepository struct {
	mu sync.RWMutex
	db *sql.DB
}

// NewWidgetRepository wires a WidgetRepository to db.
func NewWidgetRepository(db *sql.DB) *WidgetRepository {
	return &WidgetRepository{db: db}
}

// Bind attaches db after the database provider opens the connection. It lets
// the catalog provider build definitions during Register without opening I/O
// before Boot.
func (r *WidgetRepository) Bind(db *sql.DB) {
	r.mu.Lock()
	r.db = db
	r.mu.Unlock()
}

func (r *WidgetRepository) database() (*sql.DB, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.db == nil {
		return nil, errors.New("sqlite: widget repository has no database; has Boot run?")
	}

	return r.db, nil
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (r *WidgetRepository) conn(ctx context.Context) (queryer, error) {
	if active, ok := model.TransactionFromContext(ctx); ok {
		tx, ok := active.(*sqlTransaction)
		if !ok {
			return nil, fmt.Errorf("sqlite: unexpected transaction type %T", active)
		}

		return tx.tx, nil
	}

	return r.database()
}

// Begin opens a SQL transaction and returns it through the context so every
// repository operation in the action pipeline joins the same transaction.
func (r *WidgetRepository) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	db, err := r.database()
	if err != nil {
		return nil, nil, err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}

	return ctx, &sqlTransaction{tx: tx}, nil
}

type sqlTransaction struct {
	tx *sql.Tx
}

func (t *sqlTransaction) Commit(context.Context) error {
	return t.tx.Commit()
}

func (t *sqlTransaction) Rollback(context.Context) error {
	err := t.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}

	return err
}

// List returns widget rows.
func (r *WidgetRepository) List(ctx context.Context, query model.ListQuery) ([]widget.Widget, error) {
	_ = query

	conn, err := r.conn(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := conn.QueryContext(ctx, "SELECT id, name, price_cents, status, secret, created_at, updated_at FROM widgets")
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var out []widget.Widget

	for rows.Next() {
		item, err := scanWidget(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// Get returns the Widget with id, or widget.ErrNotFound.
func (r *WidgetRepository) Get(ctx context.Context, id string) (widget.Widget, error) {
	conn, err := r.conn(ctx)
	if err != nil {
		return widget.Widget{}, err
	}

	row := conn.QueryRowContext(ctx, "SELECT id, name, price_cents, status, secret, created_at, updated_at FROM widgets WHERE id = ?", id)

	item, err := scanWidget(row)
	if errors.Is(err, sql.ErrNoRows) {
		return widget.Widget{}, widget.ErrNotFound
	}

	if err != nil {
		return widget.Widget{}, err
	}

	return item, nil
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
// returns the persisted row.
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

	return r.Get(ctx, id)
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

func scanWidget(scanner interface{ Scan(dest ...any) error }) (widget.Widget, error) {
	var v widget.Widget
	if err := scanner.Scan(&v.ID, &v.Name, &v.PriceCents, &v.Status, &v.Secret, &v.CreatedAt, &v.UpdatedAt); err != nil {
		return v, err
	}

	return v, nil
}

// Compile-time confirmation the SQL adapter satisfies the domain port and the
// optional transactional capability.
var (
	_ widget.Repository = (*WidgetRepository)(nil)
	_ model.Transactor  = (*WidgetRepository)(nil)
)
