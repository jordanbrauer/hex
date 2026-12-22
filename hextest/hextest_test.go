package hextest_test

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"testing"

	"github.com/jordanbrauer/hex/env"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/provider"
)

//go:embed testdata/migrations/*.sql
var migrations embed.FS

// spyProvider records which lifecycle hooks ran.
type spyProvider struct {
	provider.Base
	registered bool
	shutdown   bool
	seenEnv    env.Environment
}

func (p *spyProvider) Register(app provider.Application) error {
	p.registered = true
	p.seenEnv = app.Environment()

	return nil
}

func (p *spyProvider) Shutdown(context.Context, provider.Application) error {
	p.shutdown = true

	return nil
}

func TestNewApp_pinnedTestEnvAndProviderRuns(t *testing.T) {
	spy := &spyProvider{}

	app := hextest.NewApp(t, spy)

	if !spy.registered {
		t.Errorf("provider.Register was not called")
	}

	if got := spy.seenEnv; got != env.Test {
		t.Errorf("provider saw env %v, want Test", got)
	}

	if got := app.Environment(); got != env.Test {
		t.Errorf("app.Environment() = %v, want Test", got)
	}
}

func TestNewApp_shutdownRunsOnCleanup(t *testing.T) {
	spy := &spyProvider{}

	// Nested test scope so t.Cleanup fires when the subtest ends,
	// giving the outer test a chance to observe the spy.
	t.Run("inner", func(t *testing.T) {
		hextest.NewApp(t, spy)
	})

	if !spy.shutdown {
		t.Errorf("provider.Shutdown was not called after subtest cleanup")
	}
}

func TestNewSQLiteDB_migratesAndSeedsIsolatedDatabase(t *testing.T) {
	const seeded = 3

	conn := hextest.NewSQLiteDB(t, hextest.SQLiteOptions{
		Migrations:    migrations,
		MigrationsDir: "testdata/migrations",
		Seed: func(ctx context.Context, conn *sql.DB) error {
			for i := 1; i <= seeded; i++ {
				if _, err := conn.ExecContext(ctx, "INSERT INTO samples (name) VALUES (?)", fmt.Sprintf("sample-%d", i)); err != nil {
					return fmt.Errorf("insert sample %d: %w", i, err)
				}
			}

			return nil
		},
	})

	rows, err := conn.QueryContext(t.Context(), "SELECT name, active FROM samples ORDER BY id")
	if err != nil {
		t.Fatalf("query seeded samples: %v", err)
	}

	defer func() { _ = rows.Close() }()

	count := 0

	for rows.Next() {
		var (
			name   string
			active int
		)

		if err := rows.Scan(&name, &active); err != nil {
			t.Fatalf("scan seeded sample: %v", err)
		}

		count++

		wantName := fmt.Sprintf("sample-%d", count)
		if name != wantName {
			t.Errorf("sample %d name = %q, want %q", count, name, wantName)
		}

		if active != 1 {
			t.Errorf("sample %d active = %d, want 1", count, active)
		}
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("iterate seeded samples: %v", err)
	}

	if count != seeded {
		t.Errorf("seeded sample count = %d, want %d", count, seeded)
	}
}

func TestNewSQLiteDB_isolatesParallelDatabases(t *testing.T) {
	for i := range 4 {
		t.Run(fmt.Sprintf("database %d", i), func(t *testing.T) {
			t.Parallel()

			name := fmt.Sprintf("parallel-%d", i)

			conn := hextest.NewSQLiteDB(t, hextest.SQLiteOptions{
				Migrations:    migrations,
				MigrationsDir: "testdata/migrations",
				Seed: func(ctx context.Context, conn *sql.DB) error {
					_, err := conn.ExecContext(ctx, "INSERT INTO samples (name) VALUES (?)", name)

					return err
				},
			})

			var got string
			if err := conn.QueryRowContext(t.Context(), "SELECT name FROM samples").Scan(&got); err != nil {
				t.Fatalf("query seeded sample: %v", err)
			}

			if got != name {
				t.Errorf("seeded sample name = %q, want %q", got, name)
			}

			var count int
			if err := conn.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM samples").Scan(&count); err != nil {
				t.Fatalf("count samples: %v", err)
			}

			if count != 1 {
				t.Errorf("sample count = %d, want 1", count)
			}
		})
	}
}

func TestNewSQLiteDB_cleansUpOnTestEnd(t *testing.T) {
	var (
		conn *sql.DB
		path string
	)

	t.Run("inner", func(t *testing.T) {
		conn = hextest.NewSQLiteDB(t, hextest.SQLiteOptions{
			Migrations:    migrations,
			MigrationsDir: "testdata/migrations",
		})

		path = databasePath(t, conn)
		if path == "" {
			t.Fatal("main database path is empty")
		}

		var count int
		if err := conn.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM samples").Scan(&count); err != nil {
			t.Fatalf("count migrated samples: %v", err)
		}

		if count != 0 {
			t.Errorf("unseeded sample count = %d, want 0", count)
		}

		if _, err := os.Stat(path); err != nil {
			t.Fatalf("database file missing while open: %v", err)
		}
	})

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("database file %q still exists after cleanup (stat err = %v)", path, err)
	}

	if err := conn.Ping(); err == nil {
		t.Errorf("database connection still open after cleanup")
	}
}

func databasePath(t *testing.T, conn *sql.DB) string {
	t.Helper()

	rows, err := conn.Query("PRAGMA database_list")
	if err != nil {
		t.Fatalf("pragma database_list: %v", err)
	}

	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			seq  int
			name string
			file sql.NullString
		)

		if err := rows.Scan(&seq, &name, &file); err != nil {
			t.Fatalf("scan pragma database_list: %v", err)
		}

		if name == "main" {
			return file.String
		}
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("iterate pragma database_list: %v", err)
	}

	t.Fatal("main database not found in pragma database_list")

	return ""
}
