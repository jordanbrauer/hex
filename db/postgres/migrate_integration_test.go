//go:build integration

// Package postgres_test exercises hex/db/postgres against a real Postgres
// server.
//
// The suite is gated twice: the integration build tag keeps it out of the
// default unit run, and HEX_TEST_POSTGRES_DSN must point at a server whose
// role may CREATE DATABASE. Every test provisions a throwaway database and
// drops it again, so tests run in parallel without sharing schema state.
package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"

	"github.com/jordanbrauer/hex/db"
	"github.com/jordanbrauer/hex/db/postgres"
)

// fixtures holds every .sql file the suite needs. The repo rule is that SQL
// lives in real files under testdata, never in Go string literals.
//
//go:embed testdata
var fixtures embed.FS

const (
	dsnEnvVar     = "HEX_TEST_POSTGRES_DSN"
	migrationsDir = "testdata/migrations"
	brokenDir     = "testdata/broken"
	queriesDir    = "testdata/queries"

	// noAppliedVersion is golang-migrate's nil version: schema_migrations has
	// no row, so the driver reports -1.
	noAppliedVersion = int64(-1)
)

func TestMigrate_appliesAllUp(t *testing.T) {
	t.Parallel()

	conn := testDatabase(t)

	if err := postgres.Migrate(conn, fixtures, migrationsDir); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if !tableExists(t, conn, "widgets") {
		t.Error("widgets table missing after Migrate")
	}

	if !columnExists(t, conn, "widgets", "color") {
		t.Error("widgets.color missing after Migrate")
	}

	if version, dirty := migrationVersion(t, conn); version != 2 || dirty {
		t.Errorf("schema_migrations = (version %d, dirty %t), want (2, false)", version, dirty)
	}
}

func TestMigrate_isIdempotent(t *testing.T) {
	t.Parallel()

	conn := testDatabase(t)

	if err := postgres.Migrate(conn, fixtures, migrationsDir); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}

	if err := postgres.Migrate(conn, fixtures, migrationsDir); err != nil {
		t.Errorf("second Migrate = %v, want nil", err)
	}

	if version, dirty := migrationVersion(t, conn); version != 2 || dirty {
		t.Errorf("schema_migrations = (version %d, dirty %t), want (2, false)", version, dirty)
	}
}

func TestMigrateDown_reversesAll(t *testing.T) {
	t.Parallel()

	conn := testDatabase(t)

	if err := postgres.Migrate(conn, fixtures, migrationsDir); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if err := postgres.MigrateDown(conn, fixtures, migrationsDir); err != nil {
		t.Fatalf("MigrateDown: %v", err)
	}

	if tableExists(t, conn, "widgets") {
		t.Error("widgets table still present after MigrateDown")
	}

	// Rolling the first migration down leaves schema_migrations empty, which
	// golang-migrate reports as the nil version.
	if version, dirty := migrationVersion(t, conn); version != noAppliedVersion || dirty {
		t.Errorf("schema_migrations = (version %d, dirty %t), want (%d, false)", version, dirty, noAppliedVersion)
	}
}

func TestMigrateSteps_movesVersionOneAtATime(t *testing.T) {
	t.Parallel()

	conn := testDatabase(t)

	if err := postgres.MigrateSteps(conn, fixtures, migrationsDir, 1); err != nil {
		t.Fatalf("Steps(1): %v", err)
	}

	if !tableExists(t, conn, "widgets") {
		t.Error("widgets table missing after Steps(1)")
	}

	if columnExists(t, conn, "widgets", "color") {
		t.Error("widgets.color present after only Steps(1)")
	}

	if version, dirty := migrationVersion(t, conn); version != 1 || dirty {
		t.Errorf("schema_migrations = (version %d, dirty %t), want (1, false)", version, dirty)
	}

	if err := postgres.MigrateSteps(conn, fixtures, migrationsDir, 1); err != nil {
		t.Fatalf("Steps(1) again: %v", err)
	}

	if !columnExists(t, conn, "widgets", "color") {
		t.Error("widgets.color missing after two Steps(1) calls")
	}

	if version, dirty := migrationVersion(t, conn); version != 2 || dirty {
		t.Errorf("schema_migrations = (version %d, dirty %t), want (2, false)", version, dirty)
	}

	if err := postgres.MigrateSteps(conn, fixtures, migrationsDir, -1); err != nil {
		t.Fatalf("Steps(-1): %v", err)
	}

	if columnExists(t, conn, "widgets", "color") {
		t.Error("widgets.color still present after Steps(-1)")
	}

	if version, dirty := migrationVersion(t, conn); version != 1 || dirty {
		t.Errorf("schema_migrations = (version %d, dirty %t), want (1, false)", version, dirty)
	}
}

func TestMigrate_missingDirFails(t *testing.T) {
	t.Parallel()

	conn := testDatabase(t)

	err := postgres.Migrate(conn, fixtures, "testdata/does-not-exist")
	if err == nil {
		t.Fatal("Migrate with a missing directory = nil, want an error")
	}

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want it to wrap fs.ErrNotExist", err)
	}

	if !strings.Contains(err.Error(), "testdata/does-not-exist") {
		t.Errorf("error = %v, want it to name the missing migrations dir", err)
	}
}

func TestMigrate_brokenMigrationSurfacesDirtyVersion(t *testing.T) {
	t.Parallel()

	conn := testDatabase(t)

	err := postgres.Migrate(conn, fixtures, brokenDir)
	if err == nil {
		t.Fatal("Migrate with a broken migration = nil, want an error")
	}

	if !strings.Contains(err.Error(), "postgres: migrate up") {
		t.Errorf("error = %v, want it wrapped as a migrate up failure", err)
	}

	version, dirty := migrationVersion(t, conn)
	if version != 1 || !dirty {
		t.Errorf("schema_migrations = (version %d, dirty %t), want (1, true)", version, dirty)
	}

	if tableExists(t, conn, "broken_widgets") {
		t.Error("broken_widgets table exists; the failed migration left DDL behind")
	}

	// A dirty database must keep failing instead of silently retrying.
	if err := postgres.Migrate(conn, fixtures, brokenDir); err == nil {
		t.Error("Migrate on a dirty database = nil, want an error")
	}
}

func TestMigrate_releasesLeasedConnectionAfterEachCall(t *testing.T) {
	t.Parallel()

	conn := testDatabase(t)
	conn.SetMaxOpenConns(1)

	assertReleased := func(call string) {
		t.Helper()

		if stats := conn.Stats(); stats.InUse != 0 {
			t.Fatalf("%s: Stats().InUse = %d, want 0", call, stats.InUse)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := conn.PingContext(ctx); err != nil {
			t.Fatalf("%s: caller pool unusable after migration: %v", call, err)
		}
	}

	if err := postgres.Migrate(conn, fixtures, "testdata/does-not-exist"); err == nil {
		t.Fatal("Migrate with a missing directory = nil, want an error")
	}
	assertReleased("missing dir")

	if err := postgres.MigrateSteps(conn, fixtures, migrationsDir, 0); err != nil {
		t.Fatalf("Steps(0): %v", err)
	}
	assertReleased("Steps(0)")

	if err := postgres.Migrate(conn, fixtures, migrationsDir); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	assertReleased("Migrate")

	if err := postgres.Migrate(conn, fixtures, migrationsDir); err != nil {
		t.Fatalf("idempotent Migrate: %v", err)
	}
	assertReleased("idempotent Migrate")

	if err := postgres.MigrateSteps(conn, fixtures, migrationsDir, -1); err != nil {
		t.Fatalf("Steps(-1): %v", err)
	}
	assertReleased("Steps(-1)")

	if err := postgres.MigrateSteps(conn, fixtures, migrationsDir, 1); err != nil {
		t.Fatalf("Steps(1): %v", err)
	}
	assertReleased("Steps(1)")

	if err := postgres.MigrateDown(conn, fixtures, migrationsDir); err != nil {
		t.Fatalf("MigrateDown: %v", err)
	}
	assertReleased("MigrateDown")

	if err := postgres.Migrate(conn, fixtures, brokenDir); err == nil {
		t.Fatal("Migrate with a broken migration = nil, want an error")
	}
	assertReleased("dirty migration")

	if err := postgres.Migrate(conn, fixtures, brokenDir); err == nil {
		t.Fatal("Migrate on a dirty database = nil, want an error")
	}
	assertReleased("dirty database retry")
}

// testDatabase creates a uniquely named database through the maintenance
// connection and returns a pool connected to it. The pool closes and the
// database drops in t.Cleanup, so tests are safe to run in parallel.
func testDatabase(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv(dsnEnvVar)
	if dsn == "" {
		t.Skipf("%s is not set; run `just postgres-up` then `just test-integration`", dsnEnvVar)
	}

	name := "hex_test_" + randomSuffix(t)

	maintenance := open(t, dsn)
	t.Cleanup(func() { _ = maintenance.Close() })

	if _, err := maintenance.ExecContext(
		context.Background(),
		databaseSQL(t, "create_database.sql", name),
	); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}

	// Registered after the maintenance cleanup, so LIFO order closes the
	// per-test pool first, then drops the database, then closes maintenance.
	t.Cleanup(func() { dropDatabase(t, maintenance, name) })

	pool := open(t, databaseDSN(t, dsn, name))
	t.Cleanup(func() { _ = pool.Close() })

	return pool
}

func open(t *testing.T, dsn string) *sql.DB {
	t.Helper()

	conn, err := db.Open(context.Background(), db.Config{
		Driver: "postgres",
		DSN:    dsn,
	})
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}

	return conn
}

// databaseDSN rewrites the maintenance DSN to point at name. Only URL form is
// supported, which is what compose.yaml, the justfile and CI all provide.
func databaseDSN(t *testing.T, dsn, name string) string {
	t.Helper()

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("%s is not a URL: %v", dsnEnvVar, err)
	}

	if (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		t.Fatalf("%s must look like postgres://user:pass@host:port/database?sslmode=disable", dsnEnvVar)
	}

	u.Path = "/" + name

	return u.String()
}

func randomSuffix(t *testing.T) string {
	t.Helper()

	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("generate database suffix: %v", err)
	}

	return hex.EncodeToString(b[:])
}

// dropDatabase closes out a per-test database. Terminate any remaining
// sessions and retry DROP DATABASE briefly so a connection still shutting down
// cannot fail the cleanup.
func dropDatabase(t *testing.T, maintenance *sql.DB, name string) {
	t.Helper()

	ctx := context.Background()
	terminate := mustSQL(t, "terminate_connections.sql")
	drop := databaseSQL(t, "drop_database.sql", name)

	for attempt := 0; attempt < 10; attempt++ {
		if _, err := maintenance.ExecContext(ctx, terminate, name); err != nil {
			t.Errorf("terminate connections to %s: %v", name, err)
			return
		}

		_, err := maintenance.ExecContext(ctx, drop)
		if err == nil {
			return
		}

		if attempt == 9 {
			t.Errorf("drop database %s: %v", name, err)
			return
		}

		time.Sleep(100 * time.Millisecond)
	}
}

func tableExists(t *testing.T, conn *sql.DB, name string) bool {
	t.Helper()

	var exists bool
	if err := conn.QueryRow(mustSQL(t, "table_exists.sql"), name).Scan(&exists); err != nil {
		t.Fatalf("query information_schema.tables for %q: %v", name, err)
	}

	return exists
}

func columnExists(t *testing.T, conn *sql.DB, table, column string) bool {
	t.Helper()

	var exists bool
	if err := conn.QueryRow(mustSQL(t, "column_exists.sql"), table, column).Scan(&exists); err != nil {
		t.Fatalf("query information_schema.columns for %q.%q: %v", table, column, err)
	}

	return exists
}

func migrationVersion(t *testing.T, conn *sql.DB) (version int64, dirty bool) {
	t.Helper()

	err := conn.QueryRow(mustSQL(t, "schema_version.sql")).Scan(&version, &dirty)
	if errors.Is(err, sql.ErrNoRows) {
		return noAppliedVersion, false
	}

	if err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}

	return version, dirty
}

// mustSQL loads a statement from testdata/queries. Keeping SQL out of Go
// string literals is a repo rule.
func mustSQL(t *testing.T, name string) string {
	t.Helper()

	b, err := fixtures.ReadFile(path.Join(queriesDir, name))
	if err != nil {
		t.Fatalf("read query %s: %v", name, err)
	}

	return strings.TrimSpace(string(b))
}

// databaseSQL loads a statement that names a database and substitutes the
// quoted identifier for the {{name}} placeholder.
func databaseSQL(t *testing.T, name, database string) string {
	t.Helper()

	return strings.ReplaceAll(mustSQL(t, name), "{{name}}", pq.QuoteIdentifier(database))
}
