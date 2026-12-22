// Package sqlite holds SQLite-backed adapters for the parity fixture.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/id"
	"github.com/jordanbrauer/hex/model"
	modelsql "github.com/jordanbrauer/hex/model/sql"

	"github.com/jordanbrauer/hex/examples/parity/domain/work"
)

// ProjectRepository implements work.ProjectRepository over SQLite.
type ProjectRepository struct {
	db    *sql.DB
	reads *modelsql.Builder[work.Project]
}

// NewProjectRepository wires a ProjectRepository to db.
func NewProjectRepository(db *sql.DB) (*ProjectRepository, error) {
	reads, err := modelsql.New[work.Project](db, modelsql.Options{Dialect: modelsql.SQLite})
	if err != nil {
		return nil, err
	}

	return &ProjectRepository{db: db, reads: reads}, nil
}

// Query returns a fresh Project read builder bound to ctx.
func (r *ProjectRepository) Query(ctx context.Context) model.Query[work.Project] {
	return r.reads.Query(ctx)
}

// Begin opens a SQL transaction so action writes and reads share a connection.
func (r *ProjectRepository) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ctx, nil, err
	}

	return ctx, modelsql.NewTx(tx), nil
}

// Create inserts input and returns the stored row with generated ID/timestamps.
func (r *ProjectRepository) Create(ctx context.Context, input work.Project) (work.Project, error) {
	conn, err := execConn(ctx, r.db)
	if err != nil {
		return work.Project{}, err
	}

	if input.ID == "" {
		input.ID = id.UUIDv7()
	}

	now := time.Now().UTC()
	if input.CreatedAt.IsZero() {
		input.CreatedAt = now
	}

	if input.UpdatedAt.IsZero() {
		input.UpdatedAt = input.CreatedAt
	}

	_, err = conn.ExecContext(ctx,
		"INSERT INTO projects (id, name, status, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		input.ID, input.Name, input.Status, input.Description, input.CreatedAt, input.UpdatedAt)
	if err != nil {
		return work.Project{}, err
	}

	return input, nil
}

// Update rewrites the row with id and returns the persisted row.
func (r *ProjectRepository) Update(ctx context.Context, id string, input work.Project) (work.Project, error) {
	conn, err := execConn(ctx, r.db)
	if err != nil {
		return work.Project{}, err
	}

	if input.UpdatedAt.IsZero() {
		input.UpdatedAt = time.Now().UTC()
	}

	result, err := conn.ExecContext(ctx,
		"UPDATE projects SET name = ?, status = ?, description = ?, updated_at = ? WHERE id = ?",
		input.Name, input.Status, input.Description, input.UpdatedAt, id)
	if err != nil {
		return work.Project{}, err
	}

	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return work.Project{}, work.ErrNotFound
	}

	return r.Query(ctx).WhereEq("id", id).First()
}

// Delete removes the Project with id.
func (r *ProjectRepository) Delete(ctx context.Context, id string) error {
	conn, err := execConn(ctx, r.db)
	if err != nil {
		return err
	}

	result, err := conn.ExecContext(ctx, "DELETE FROM projects WHERE id = ?", id)
	if err != nil {
		return err
	}

	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return work.ErrNotFound
	}

	return nil
}

// TaskRepository implements work.TaskRepository over SQLite.
type TaskRepository struct {
	db    *sql.DB
	reads *modelsql.Builder[work.Task]
}

// NewTaskRepository wires a TaskRepository to db.
func NewTaskRepository(db *sql.DB) (*TaskRepository, error) {
	reads, err := modelsql.New[work.Task](db, modelsql.Options{Dialect: modelsql.SQLite})
	if err != nil {
		return nil, err
	}

	return &TaskRepository{db: db, reads: reads}, nil
}

// Query returns a fresh Task read builder bound to ctx.
func (r *TaskRepository) Query(ctx context.Context) model.Query[work.Task] {
	return r.reads.Query(ctx)
}

// Begin opens a SQL transaction so action writes and reads share a connection.
func (r *TaskRepository) Begin(ctx context.Context) (context.Context, model.Transaction, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ctx, nil, err
	}

	return ctx, modelsql.NewTx(tx), nil
}

// Create inserts input and returns the stored row with generated ID/timestamps.
func (r *TaskRepository) Create(ctx context.Context, input work.Task) (work.Task, error) {
	conn, err := execConn(ctx, r.db)
	if err != nil {
		return work.Task{}, err
	}

	if input.ID == "" {
		input.ID = id.UUIDv7()
	}

	now := time.Now().UTC()
	if input.CreatedAt.IsZero() {
		input.CreatedAt = now
	}

	if input.UpdatedAt.IsZero() {
		input.UpdatedAt = input.CreatedAt
	}

	_, err = conn.ExecContext(ctx,
		"INSERT INTO tasks (id, project_id, title, status, priority, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		input.ID, input.ProjectID, input.Title, input.Status, input.Priority, input.CreatedAt, input.UpdatedAt)
	if err != nil {
		return work.Task{}, err
	}

	return input, nil
}

// Update rewrites the row with id and returns the persisted row.
func (r *TaskRepository) Update(ctx context.Context, id string, input work.Task) (work.Task, error) {
	conn, err := execConn(ctx, r.db)
	if err != nil {
		return work.Task{}, err
	}

	if input.UpdatedAt.IsZero() {
		input.UpdatedAt = time.Now().UTC()
	}

	result, err := conn.ExecContext(ctx,
		"UPDATE tasks SET project_id = ?, title = ?, status = ?, priority = ?, updated_at = ? WHERE id = ?",
		input.ProjectID, input.Title, input.Status, input.Priority, input.UpdatedAt, id)
	if err != nil {
		return work.Task{}, err
	}

	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return work.Task{}, work.ErrNotFound
	}

	return r.Query(ctx).WhereEq("id", id).First()
}

// Delete removes the Task with id.
func (r *TaskRepository) Delete(ctx context.Context, id string) error {
	conn, err := execConn(ctx, r.db)
	if err != nil {
		return err
	}

	result, err := conn.ExecContext(ctx, "DELETE FROM tasks WHERE id = ?", id)
	if err != nil {
		return err
	}

	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return work.ErrNotFound
	}

	return nil
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func execConn(ctx context.Context, db *sql.DB) (execer, error) {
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

	return db, nil
}

var (
	_ work.ProjectRepository = (*ProjectRepository)(nil)
	_ model.Transactor       = (*ProjectRepository)(nil)
	_ work.TaskRepository    = (*TaskRepository)(nil)
	_ model.Transactor       = (*TaskRepository)(nil)
)
