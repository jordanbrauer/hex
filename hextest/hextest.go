// Package hextest bootstraps a hex.App, throwaway SQLite databases, and
// side-effect test doubles for tests.
//
// NewApp boots a hex.App with env pinned to Test, providers registered,
// Bootstrap run, and Shutdown scheduled via t.Cleanup:
//
//	func TestSomething(t *testing.T) {
//	    app := hextest.NewApp(t, app.Providers()...)
//	    // ...
//	}
//
// where the consumer's app package exposes a Providers() []provider.Service
// helper that returns the same slice its Boot() function uses. This lets
// tests exercise the real wiring while config env overlays
// (config/<name>.test.toml) redirect drivers to memory/in-process
// implementations.
//
// NewSQLiteDB opens an isolated SQLite database in t.TempDir, applies the
// app's raw SQL migrations, runs an optional seed callback, and closes the
// connection via t.Cleanup:
//
//	func TestRepository(t *testing.T) {
//	    conn := hextest.NewSQLiteDB(t, hextest.SQLiteOptions{
//	        Migrations: database.Migrations,
//	        MigrationsDir: database.MigrationsDir,
//	        Seed: func(ctx context.Context, conn *sql.DB) error {
//	            repo, err := sqlite.NewWidgetRepository(conn)
//	            if err != nil {
//	                return err
//	            }
//
//	            return (seeders.DatabaseSeeder{}).Run(ctx, seeders.Deps{Widgets: repo})
//	        },
//	    })
//	    // ...
//	}
//
// For typical action and service tests, NewEventRecorder records named events
// emitted on an *events.Bus, NewRecordingQueue captures published messages and
// their options, NewRecordingCache wraps a cache.Cache and records operations
// while asserting state, and NewDisk opens a temporary local disk with
// filesystem assertions. Each helper is isolated per call, safe for concurrent
// use, and schedules cleanup with t.Cleanup where it owns a resource.
package hextest

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/db"
	"github.com/jordanbrauer/hex/db/sqlite"
	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/provider"
)

// SeedFunc seeds a throwaway test database after its migrations have run. Use
// it to invoke app-owned factories or seeders against the connection.
type SeedFunc func(ctx context.Context, db *sql.DB) error

// SQLiteOptions configures the throwaway SQLite database returned by
// NewSQLiteDB.
type SQLiteOptions struct {
	// Migrations is the filesystem holding the app's raw SQL migrations,
	// normally an embedded database.Migrations. Required.
	Migrations fs.FS

	// MigrationsDir is the directory within Migrations holding the paired
	// *.up.sql and *.down.sql files. An empty dir means the FS root.
	MigrationsDir string

	// Seed, when non-nil, runs after migrations on the same connection. Nil
	// leaves the migrated schema empty.
	Seed SeedFunc
}

// NewApp constructs a fully-booted hex.App with:
//   - Environment pinned to env.Test (redundant with env.Detect's
//     testing.Testing() branch, but explicit for readability)
//   - Every provider passed here registered
//   - Bootstrap run against context.Background
//   - Shutdown scheduled via t.Cleanup
//
// If Register or Bootstrap fails, the test fails immediately (via
// t.Fatal). Callers who want to control the ctx or handle errors
// themselves should assemble the app manually.
func NewApp(t *testing.T, providers ...provider.Service) *hex.App {
	t.Helper()

	app := hex.New(hex.WithEnvironment(env.Test))

	if err := app.Register(providers...); err != nil {
		t.Fatalf("hextest: register: %v", err)
	}

	if err := app.Bootstrap(context.Background()); err != nil {
		t.Fatalf("hextest: bootstrap: %v", err)
	}

	t.Cleanup(func() {
		if err := app.Shutdown(context.Background()); err != nil {
			t.Errorf("hextest: shutdown: %v", err)
		}
	})

	return app
}

// NewSQLiteDB opens an isolated SQLite database in a per-test t.TempDir file,
// applies the raw SQL migrations from opts.Migrations, runs opts.Seed when set,
// and closes the connection via t.Cleanup. The temp directory is removed after
// the connection closes.
//
// Every call owns its directory and single-connection pool, with no production
// config, provider, or package-level default touched, so separate calls are
// isolated and safe to use from parallel tests. Open, migrate, and seed
// failures fail the test immediately with a hextest: message.
func NewSQLiteDB(t *testing.T, opts SQLiteOptions) *sql.DB {
	t.Helper()

	if opts.Migrations == nil {
		t.Fatal("hextest: sqlite: SQLiteOptions.Migrations is required")
	}

	dsn := "file:" + filepath.Join(t.TempDir(), "test.db")

	conn, err := db.Open(context.Background(), db.Config{
		Driver:       "sqlite",
		DSN:          dsn,
		MaxOpenConns: 1,
	})
	if err != nil {
		t.Fatalf("hextest: sqlite open: %v", err)
	}

	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("hextest: sqlite close: %v", err)
		}
	})

	if err := sqlite.Migrate(conn, opts.Migrations, opts.MigrationsDir); err != nil {
		t.Fatalf("hextest: sqlite migrate: %v", err)
	}

	if opts.Seed != nil {
		if err := opts.Seed(context.Background(), conn); err != nil {
			t.Fatalf("hextest: sqlite seed: %v", err)
		}
	}

	return conn
}
