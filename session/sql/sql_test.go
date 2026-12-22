package sql_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jordanbrauer/hex/db"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/sessiontest"
	sessionsql "github.com/jordanbrauer/hex/session/sql"
)

func TestSQLStore_satisfiesSharedContract(t *testing.T) {
	sessiontest.Run(t, func(t *testing.T) session.Store {
		return openSQLite(t)
	})
}

func openSQLite(t *testing.T) *sessionsql.Store {
	t.Helper()

	conn := openSQLiteDB(t)

	store, err := sessionsql.New(conn, sessionsql.Options{Dialect: sessionsql.SQLite})
	if err != nil {
		t.Fatalf("sql.New: %v", err)
	}

	return store
}

func openSQLiteDB(t *testing.T) *sql.DB {
	t.Helper()

	path := filepath.Join(t.TempDir(), "sessions.db")
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	conn, err := db.Open(context.Background(), db.Config{
		Driver:       "sqlite",
		DSN:          dsn,
		MaxOpenConns: 4,
	})
	if err != nil {
		t.Fatalf("db.Open(sqlite): %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	if err := sessionsql.Migrate(context.Background(), conn, sessionsql.SQLite); err != nil {
		t.Fatalf("session/sql.Migrate: %v", err)
	}

	return conn
}

func newID(t *testing.T) string {
	t.Helper()

	id, err := session.NewID()
	if err != nil {
		t.Fatalf("session.NewID: %v", err)
	}

	return id
}

func TestSQLStore_migrationSQLIsEmbeddedIdempotentAndDialectSpecific(t *testing.T) {
	ctx := context.Background()

	sqliteUp, sqliteDown, err := sessionsql.MigrationSQL(sessionsql.SQLite)
	if err != nil {
		t.Fatalf("MigrationSQL(sqlite): %v", err)
	}

	if !strings.Contains(sqliteUp, "CREATE TABLE IF NOT EXISTS sessions") || !strings.Contains(sqliteUp, "BLOB") {
		t.Errorf("sqlite up migration = %q, want CREATE TABLE with BLOB", sqliteUp)
	}

	if !strings.Contains(sqliteDown, "DROP TABLE IF EXISTS sessions") {
		t.Errorf("sqlite down migration = %q, want DROP TABLE", sqliteDown)
	}

	postgresUp, _, err := sessionsql.MigrationSQL(sessionsql.Postgres)
	if err != nil {
		t.Fatalf("MigrationSQL(postgres): %v", err)
	}

	if !strings.Contains(postgresUp, "CREATE TABLE IF NOT EXISTS sessions") ||
		!strings.Contains(postgresUp, "BYTEA") ||
		!strings.Contains(postgresUp, "BIGINT") {
		t.Errorf("postgres up migration = %q, want CREATE TABLE with BYTEA and BIGINT", postgresUp)
	}

	if _, _, err := sessionsql.MigrationSQL(sessionsql.Dialect("mysql")); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("MigrationSQL(mysql) = %v, want ErrInvalidConfig", err)
	}

	conn := openSQLiteDB(t)

	if err := sessionsql.Migrate(ctx, conn, sessionsql.SQLite); err != nil {
		t.Errorf("second Migrate = %v, want nil (idempotent)", err)
	}

	if err := sessionsql.Migrate(ctx, nil, sessionsql.SQLite); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("Migrate(nil) = %v, want ErrInvalidConfig", err)
	}

	for raw, want := range map[string]sessionsql.Dialect{
		"":         sessionsql.SQLite,
		"sqlite":   sessionsql.SQLite,
		"postgres": sessionsql.Postgres,
	} {
		got, err := sessionsql.ParseDialect(raw)
		if err != nil || got != want {
			t.Errorf("ParseDialect(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}

	if _, err := sessionsql.New(nil, sessionsql.Options{}); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("New(nil) = %v, want ErrInvalidConfig", err)
	}
}

func TestSQLStore_satisfiesCreateLoadSaveDestroyContract(t *testing.T) {
	ctx := context.Background()
	store := openSQLite(t)

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("user_id", "9"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, ok := loaded.Get("user_id"); !ok || got != "9" {
		t.Errorf("Get(user_id) = %v, %v; want 9, true", got, ok)
	}

	record, err := store.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}

	if err := store.Create(ctx, record); !errors.Is(err, session.ErrExists) {
		t.Errorf("duplicate store.Create = %v, want ErrExists", err)
	}

	missingID := newID(t)

	if err := store.Save(ctx, session.Record{ID: missingID, Data: []byte("x")}); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("store.Save(missing) = %v, want ErrNotFound", err)
	}

	if _, err := store.Load(ctx, missingID); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("store.Load(missing) = %v, want ErrNotFound", err)
	}

	if err := store.Destroy(ctx, missingID); err != nil {
		t.Errorf("store.Destroy(missing) = %v, want nil", err)
	}

	for _, id := range []string{"", "../escape", "short"} {
		if _, err := store.Load(ctx, id); !errors.Is(err, session.ErrInvalidID) {
			t.Errorf("store.Load(%q) = %v, want ErrInvalidID", id, err)
		}
	}

	if err := manager.Destroy(ctx, sess.ID()); err != nil {
		t.Fatalf("manager.Destroy: %v", err)
	}

	if _, err := store.Load(ctx, sess.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("store.Load(destroyed) = %v, want ErrNotFound", err)
	}
}

func TestSQLStore_hashesSessionIDsAtRest(t *testing.T) {
	ctx := context.Background()
	conn := openSQLiteDB(t)

	store, err := sessionsql.New(conn, sessionsql.Options{Dialect: sessionsql.SQLite})
	if err != nil {
		t.Fatalf("sql.New: %v", err)
	}

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	var (
		hash string
		data []byte
	)

	if err := conn.QueryRowContext(ctx, "SELECT id_hash, data FROM sessions").Scan(&hash, &data); err != nil {
		t.Fatalf("select stored session: %v", err)
	}

	if len(hash) != 64 {
		t.Errorf("id_hash length = %d, want 64 hex characters", len(hash))
	}

	if hash == sess.ID() {
		t.Error("id_hash stores the raw session ID")
	}

	if strings.Contains(hash, sess.ID()) || strings.Contains(string(data), sess.ID()) {
		t.Error("raw session ID appears in persisted session row")
	}

	var rawMatches int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions WHERE id_hash = ?", sess.ID()).Scan(&rawMatches); err != nil {
		t.Fatalf("count raw id: %v", err)
	}

	if rawMatches != 0 {
		t.Errorf("raw session ID matched %d rows, want 0", rawMatches)
	}
}

func TestSQLStore_gcRemovesExpiredIdleAndManagerRemovesCorruptRows(t *testing.T) {
	ctx := context.Background()
	conn := openSQLiteDB(t)

	store, err := sessionsql.New(conn, sessionsql.Options{Dialect: sessionsql.SQLite})
	if err != nil {
		t.Fatalf("sql.New: %v", err)
	}

	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	create := func(id string, lastSeen, expires time.Time, data []byte) {
		t.Helper()

		if err := store.Create(ctx, session.Record{
			ID:         id,
			Data:       data,
			CreatedAt:  now.Add(-time.Hour),
			LastSeenAt: lastSeen,
			ExpiresAt:  expires,
		}); err != nil {
			t.Fatalf("store.Create: %v", err)
		}
	}

	activeID := newID(t)
	expiredID := newID(t)
	idleID := newID(t)

	create(activeID, now, now.Add(time.Hour), []byte("opaque"))
	create(expiredID, now, now.Add(-time.Second), []byte("opaque"))
	create(idleID, now.Add(-20*time.Minute), now.Add(time.Hour), []byte("opaque"))

	if removed, err := store.GC(ctx, now, 0); err != nil || removed != 1 {
		t.Fatalf("GC(no idle) = %d, %v; want 1 absolute expired removed", removed, err)
	}

	if _, err := store.Load(ctx, idleID); err != nil {
		t.Errorf("idle session removed when idle timeout disabled: %v", err)
	}

	if removed, err := store.GC(ctx, now, 10*time.Minute); err != nil || removed != 1 {
		t.Fatalf("GC(idle) = %d, %v; want 1 idle expired removed", removed, err)
	}

	if record, err := store.Load(ctx, activeID); err != nil || record.ID != activeID {
		t.Errorf("Load(active) = %+v, %v; want active record", record, err)
	}

	corruptID := newID(t)
	create(corruptID, now, now.Add(time.Hour), []byte("{not-json"))

	manager, err := session.New(store, session.Options{Clock: func() time.Time { return now }})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	if _, err := manager.Load(ctx, corruptID); !errors.Is(err, session.ErrCorrupt) {
		t.Errorf("manager.Load(corrupt) = %v, want ErrCorrupt", err)
	}

	var remaining int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions WHERE id_hash = ?", mustHash(t, corruptID)).Scan(&remaining); err != nil {
		t.Fatalf("count corrupt row: %v", err)
	}

	if remaining != 0 {
		t.Errorf("corrupt session row remaining = %d, want 0", remaining)
	}
}

//nolint:gocognit // concurrent worker orchestration asserts independent failure paths.
func TestSQLStore_concurrentAccessIsSafe(t *testing.T) {
	ctx := context.Background()
	store := openSQLite(t)

	manager, err := session.New(store, session.Options{
		Lifetime:    time.Hour,
		IdleTimeout: time.Hour,
	})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	const workers = 12

	var wg sync.WaitGroup

	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(n int) {
			defer wg.Done()

			sess, err := manager.Create(ctx)
			if err != nil {
				errs <- fmt.Errorf("create %d: %w", n, err)

				return
			}

			if err := sess.Set("worker", n); err != nil {
				errs <- fmt.Errorf("set %d: %w", n, err)

				return
			}

			if err := manager.Save(ctx, sess); err != nil {
				errs <- fmt.Errorf("save %d: %w", n, err)

				return
			}

			if err := manager.Regenerate(ctx, sess); err != nil {
				errs <- fmt.Errorf("regenerate %d: %w", n, err)

				return
			}

			if _, err := manager.Load(ctx, sess.ID()); err != nil {
				errs <- fmt.Errorf("load %d: %w", n, err)

				return
			}

			if _, err := manager.GC(ctx); err != nil {
				errs <- fmt.Errorf("gc %d: %w", n, err)

				return
			}

			if err := manager.Destroy(ctx, sess.ID()); err != nil {
				errs <- fmt.Errorf("destroy %d: %w", n, err)
			}
		}(i)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}
}

func mustHash(t *testing.T, id string) string {
	t.Helper()

	// The store hashes IDs with SHA-256 hex; duplicate the public contract here
	// to inspect one row without reaching into package internals.
	if err := session.ValidateID(id); err != nil {
		t.Fatalf("ValidateID(%q): %v", id, err)
	}

	sum := sha256.Sum256([]byte(id))

	return hex.EncodeToString(sum[:])
}
