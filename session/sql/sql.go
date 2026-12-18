// Package sql implements the hex/session Store contract over a database/sql
// connection supplied by hex/db or hex/db/provider.
//
// Sessions are stored in a "sessions" table keyed by the SHA-256 hash of the
// session ID, so raw bearer IDs never reach the database. Queries are written
// for SQLite and Postgres and rebound automatically for each dialect's
// placeholder syntax. Timestamps are stored as Unix nanoseconds in BIGINT
// columns for portability.
//
// The package ships embedded up/down SQL migration files for both dialects.
// Call MigrationSQL to emit them from a generated application migration, or
// Migrate to create the table directly in tests and tooling. The provider does
// not run migrations automatically; applications own their migrations.
package sql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/jordanbrauer/hex/session"
)

// Dialect names a supported SQL backend.
type Dialect string

const (
	// SQLite is the SQLite dialect.
	SQLite Dialect = "sqlite"

	// Postgres is the PostgreSQL dialect.
	Postgres Dialect = "postgres"
)

const (
	migrationUp   = "000001_create_sessions.up.sql"
	migrationDown = "000001_create_sessions.down.sql"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrationsFS embed.FS

// Options configures a SQL Store.
type Options struct {
	// Dialect selects the SQL placeholder syntax. Empty defaults to SQLite.
	// "sqlite3", "postgresql", and "pgx" are accepted aliases.
	Dialect Dialect
}

// Store is a database-backed implementation of session.Store. It is safe for
// concurrent use and never owns or closes the supplied *sql.DB.
type Store struct {
	db      *sql.DB
	dialect Dialect
}

// ParseDialect normalizes a configured driver or dialect name into a supported
// Dialect. Empty defaults to SQLite. Unknown names return
// session.ErrInvalidConfig.
func ParseDialect(raw string) (Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "sqlite", "sqlite3":
		return SQLite, nil
	case "postgres", "postgresql", "pgx":
		return Postgres, nil
	default:
		return "", session.ErrInvalidConfig.With("field", "sql.dialect")
	}
}

// New returns a Store over db. It performs no I/O and does not verify that the
// sessions table exists; run the migration first.
func New(db *sql.DB, opts Options) (*Store, error) {
	if db == nil {
		return nil, session.ErrInvalidConfig.With("field", "db")
	}

	dialect, err := ParseDialect(string(opts.Dialect))
	if err != nil {
		return nil, err
	}

	return &Store{db: db, dialect: dialect}, nil
}

// Create inserts a new session record. An existing ID returns
// session.ErrExists.
func (s *Store) Create(ctx context.Context, record session.Record) error {
	hash, err := hashID(record.ID)
	if err != nil {
		return err
	}

	var exists int

	err = s.db.QueryRowContext(ctx, s.bind("SELECT 1 FROM sessions WHERE id_hash = ?"), hash).Scan(&exists)
	switch {
	case err == nil:
		return session.ErrExists
	case !errors.Is(err, sql.ErrNoRows):
		return storeErr("check create", err)
	}

	_, err = s.db.ExecContext(
		ctx,
		s.bind("INSERT INTO sessions (id_hash, data, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)"),
		hash,
		record.Data,
		encodeTime(record.CreatedAt),
		encodeTime(record.LastSeenAt),
		encodeTime(record.ExpiresAt),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return session.ErrExists
		}

		return storeErr("create", err)
	}

	return nil
}

// Load reads a session record by ID. Missing records return
// session.ErrNotFound.
func (s *Store) Load(ctx context.Context, id string) (session.Record, error) {
	hash, err := hashID(id)
	if err != nil {
		return session.Record{}, err
	}

	var (
		data       []byte
		createdAt  int64
		lastSeenAt int64
		expiresAt  int64
	)

	err = s.db.QueryRowContext(
		ctx,
		s.bind("SELECT data, created_at, last_seen_at, expires_at FROM sessions WHERE id_hash = ?"),
		hash,
	).Scan(&data, &createdAt, &lastSeenAt, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return session.Record{}, session.ErrNotFound
	}

	if err != nil {
		return session.Record{}, storeErr("load", err)
	}

	return session.Record{
		ID:         id,
		Data:       append([]byte(nil), data...),
		CreatedAt:  decodeTime(createdAt),
		LastSeenAt: decodeTime(lastSeenAt),
		ExpiresAt:  decodeTime(expiresAt),
	}, nil
}

// Save updates an existing session record. A missing record returns
// session.ErrNotFound.
func (s *Store) Save(ctx context.Context, record session.Record) error {
	hash, err := hashID(record.ID)
	if err != nil {
		return err
	}

	result, err := s.db.ExecContext(
		ctx,
		s.bind("UPDATE sessions SET data = ?, created_at = ?, last_seen_at = ?, expires_at = ? WHERE id_hash = ?"),
		record.Data,
		encodeTime(record.CreatedAt),
		encodeTime(record.LastSeenAt),
		encodeTime(record.ExpiresAt),
		hash,
	)
	if err != nil {
		return storeErr("save", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return storeErr("save rows affected", err)
	}

	if affected == 0 {
		return session.ErrNotFound
	}

	return nil
}

// Destroy removes a session record by ID. Missing records are not an error.
func (s *Store) Destroy(ctx context.Context, id string) error {
	hash, err := hashID(id)
	if err != nil {
		return err
	}

	if _, err := s.db.ExecContext(ctx, s.bind("DELETE FROM sessions WHERE id_hash = ?"), hash); err != nil {
		return storeErr("destroy", err)
	}

	return nil
}

// GC removes expired sessions and returns the number removed.
func (s *Store) GC(ctx context.Context, now time.Time, idleTimeout time.Duration) (int, error) {
	nowNs := encodeTime(now)

	var (
		result sql.Result
		err    error
	)

	if idleTimeout > 0 {
		idleBefore := encodeTime(now.Add(-idleTimeout))
		result, err = s.db.ExecContext(
			ctx,
			s.bind("DELETE FROM sessions WHERE (expires_at > 0 AND expires_at <= ?) OR (last_seen_at > 0 AND last_seen_at <= ?)"),
			nowNs,
			idleBefore,
		)
	} else {
		result, err = s.db.ExecContext(
			ctx,
			s.bind("DELETE FROM sessions WHERE expires_at > 0 AND expires_at <= ?"),
			nowNs,
		)
	}

	if err != nil {
		return 0, storeErr("gc", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return 0, storeErr("gc rows affected", err)
	}

	if affected < 0 {
		return 0, nil
	}

	return int(affected), nil
}

// MigrationSQL returns the embedded raw up and down SQL migration statements
// for dialect. Generated applications can emit them as an app-owned
// timestamped migration.
func MigrationSQL(dialect Dialect) (string, string, error) {
	normalized, err := ParseDialect(string(dialect))
	if err != nil {
		return "", "", err
	}

	dir := path.Join("migrations", string(normalized))

	up, err := fs.ReadFile(migrationsFS, path.Join(dir, migrationUp))
	if err != nil {
		return "", "", storeErr("read up migration", err)
	}

	down, err := fs.ReadFile(migrationsFS, path.Join(dir, migrationDown))
	if err != nil {
		return "", "", storeErr("read down migration", err)
	}

	return string(up), string(down), nil
}

// Migrate executes the embedded up migration against db. The statements are
// idempotent (CREATE TABLE/INDEX IF NOT EXISTS), so repeated calls succeed.
func Migrate(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return session.ErrInvalidConfig.With("field", "db")
	}

	up, _, err := MigrationSQL(dialect)
	if err != nil {
		return err
	}

	if _, err := db.ExecContext(ctx, up); err != nil {
		return storeErr("migrate", err)
	}

	return nil
}

func (s *Store) bind(query string) string {
	if s.dialect != Postgres {
		return query
	}

	var out strings.Builder

	out.Grow(len(query) + 8)

	index := 0

	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			index++
			out.WriteByte('$')
			out.WriteString(strconv.Itoa(index))

			continue
		}

		out.WriteByte(query[i])
	}

	return out.String()
}

func hashID(id string) (string, error) {
	if err := session.ValidateID(id); err != nil {
		return "", err
	}

	sum := sha256.Sum256([]byte(id))

	return hex.EncodeToString(sum[:]), nil
}

func encodeTime(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}

	return t.UTC().UnixNano()
}

func decodeTime(ns int64) time.Time {
	if ns == 0 {
		return time.Time{}
	}

	return time.Unix(0, ns).UTC()
}

func isUniqueViolation(err error) bool {
	message := strings.ToLower(err.Error())

	return strings.Contains(message, "unique constraint") ||
		strings.Contains(message, "duplicate key") ||
		strings.Contains(message, "23505")
}

func storeErr(operation string, err error) error {
	return session.ErrStore.Wrap(fmt.Errorf("session/sql %s: %w", operation, err))
}

var _ session.Store = (*Store)(nil)
