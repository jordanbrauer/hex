// Package postgres runs golang-migrate migrations against a Postgres database.
//
// This package intentionally lives outside hex/db so consumers who use a
// different dialect never link the Postgres migration driver. Import it
// only when you need Postgres migrations.
//
// The SQL driver itself (e.g. github.com/lib/pq or github.com/jackc/pgx)
// is still the caller's responsibility to blank-import.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	migpg "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// Migrate applies all pending Up migrations from the filesystem. Returns nil
// if there are no changes.
//
// The caller retains ownership of sqldb; this function never closes it. Each
// call leases one pooled connection for golang-migrate and closes the migrator
// before returning, which releases that connection back to the pool.
func Migrate(sqldb *sql.DB, migrations fs.FS, dir string) error {
	return runMigrator(sqldb, migrations, dir, func(m *migrate.Migrate) error {
		if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("postgres: migrate up: %w", err)
		}

		return nil
	})
}

// MigrateDown rolls back every applied migration. sqldb is not closed; the
// connection leased for the call is released before returning.
func MigrateDown(sqldb *sql.DB, migrations fs.FS, dir string) error {
	return runMigrator(sqldb, migrations, dir, func(m *migrate.Migrate) error {
		if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("postgres: migrate down: %w", err)
		}

		return nil
	})
}

// MigrateSteps applies n migrations up (n > 0) or down (n < 0). sqldb is not
// closed; the connection leased for the call is released before returning.
func MigrateSteps(sqldb *sql.DB, migrations fs.FS, dir string, n int) error {
	return runMigrator(sqldb, migrations, dir, func(m *migrate.Migrate) error {
		if err := m.Steps(n); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("postgres: migrate steps %d: %w", n, err)
		}

		return nil
	})
}

// runMigrator builds a migrator, runs op, and always closes it so the leased
// connection returns to sqldb's pool. A migration error wins over a close
// error; close errors surface only when op succeeded.
func runMigrator(sqldb *sql.DB, migrations fs.FS, dir string, op func(*migrate.Migrate) error) (err error) {
	m, err := newMigrator(sqldb, migrations, dir)
	if err != nil {
		return err
	}

	defer func() {
		sourceErr, driverErr := m.Close()
		if err != nil {
			return
		}

		if sourceErr != nil {
			err = fmt.Errorf("postgres: close migration source: %w", sourceErr)
			return
		}

		if driverErr != nil {
			err = fmt.Errorf("postgres: close migration driver: %w", driverErr)
		}
	}()

	return op(m)
}

func newMigrator(sqldb *sql.DB, migrations fs.FS, dir string) (*migrate.Migrate, error) {
	if dir == "" {
		dir = "."
	}

	if _, err := fs.ReadDir(migrations, dir); err != nil {
		return nil, fmt.Errorf("postgres: open embedded migrations dir %q: %w", dir, err)
	}

	source, err := iofs.New(migrations, dir)
	if err != nil {
		return nil, fmt.Errorf("postgres: open embedded migrations: %w", err)
	}

	// golang-migrate's WithInstance leases a connection and its Close closes
	// both that connection and the caller's *sql.DB. Lease the connection here
	// and use WithConnection, whose Close releases only the connection.
	ctx := context.Background()
	conn, err := sqldb.Conn(ctx)
	if err != nil {
		_ = source.Close()
		return nil, fmt.Errorf("postgres: lease migration connection: %w", err)
	}

	driver, err := migpg.WithConnection(ctx, conn, &migpg.Config{})
	if err != nil {
		_ = conn.Close()
		_ = source.Close()
		return nil, fmt.Errorf("postgres: init migration driver: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", source, "postgres", driver)
	if err != nil {
		_ = driver.Close()
		_ = source.Close()
		return nil, fmt.Errorf("postgres: init migrator: %w", err)
	}

	return m, nil
}
