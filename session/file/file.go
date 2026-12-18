// Package file implements the hex/session Store contract against the local
// filesystem.
//
// It is intended for local and demo applications without a database: the
// provider selects it automatically when no database is configured. Sessions
// live in a single directory (default "data/sessions") that is created with
// mode 0700 and stored as 0600 files named by the SHA-256 hash of the session
// ID, so raw bearer IDs never appear on disk. Writes use a temporary file plus
// atomic link or rename, permissions are enforced rather than left to the
// process umask, and GC sweeps expired and corrupt session files.
//
// This driver is not a shipped memory cache and must not substitute for a
// shared store when multiple application instances need the same sessions.
package file

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/jordanbrauer/hex/session"
)

const (
	// DefaultDir is the default directory that holds session files.
	DefaultDir = "data/sessions"

	// DefaultMaxBytes is the default maximum encoded record file size. It
	// bounds reads so a corrupt or tampered file cannot exhaust memory.
	DefaultMaxBytes int64 = 64 * 1024

	recordVersion = 1
	dirMode       = 0o700
	fileMode      = 0o600
)

var recordFileName = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

// Options configures a file Store.
type Options struct {
	// Dir is the directory holding session files. Empty uses DefaultDir.
	// The directory is created with mode 0700 and must not be a symlink.
	Dir string

	// MaxBytes bounds the encoded size of one session file. Zero uses
	// DefaultMaxBytes. Oversized reads and writes return session.ErrTooLarge.
	MaxBytes int64
}

// Store is a filesystem-backed implementation of session.Store. It is safe
// for concurrent use.
type Store struct {
	mu       sync.RWMutex
	dir      string
	maxBytes int64
}

// New opens (creating if needed) the session directory and returns a file
// Store. It enforces 0700 directory permissions and rejects a symlinked
// directory.
func New(opts Options) (*Store, error) {
	dir := opts.Dir
	if dir == "" {
		dir = DefaultDir
	}

	maxBytes := opts.MaxBytes
	if maxBytes == 0 {
		maxBytes = DefaultMaxBytes
	}

	if maxBytes < 0 {
		return nil, session.ErrInvalidConfig.With("field", "file.max_bytes")
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, storeErr("resolve directory", err)
	}

	if err := os.MkdirAll(abs, dirMode); err != nil {
		return nil, storeErr("create directory", err)
	}

	info, err := os.Lstat(abs)
	if err != nil {
		return nil, storeErr("stat directory", err)
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, session.ErrInvalidConfig.With("field", "file.dir")
	}

	if err := os.Chmod(abs, dirMode); err != nil {
		return nil, storeErr("secure directory", err)
	}

	return &Store{dir: abs, maxBytes: maxBytes}, nil
}

// Create persists a new session record. An existing record with the same ID
// returns session.ErrExists.
func (s *Store) Create(ctx context.Context, record session.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return session.ErrStore.Wrap(err)
	}

	name, err := recordName(record.ID)
	if err != nil {
		return err
	}

	return s.writeRecord(filepath.Join(s.dir, name), encodeFileRecord(record), true)
}

// Load reads a session record by ID. Missing records return
// session.ErrNotFound, corrupt files return session.ErrCorrupt, and oversized
// files return session.ErrTooLarge.
func (s *Store) Load(ctx context.Context, id string) (session.Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := ctx.Err(); err != nil {
		return session.Record{}, session.ErrStore.Wrap(err)
	}

	name, err := recordName(id)
	if err != nil {
		return session.Record{}, err
	}

	record, err := s.readRecord(filepath.Join(s.dir, name))
	if err != nil {
		return session.Record{}, err
	}

	record.ID = id

	return record, nil
}

// Save atomically replaces an existing session record. A missing record
// returns session.ErrNotFound.
func (s *Store) Save(ctx context.Context, record session.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return session.ErrStore.Wrap(err)
	}

	name, err := recordName(record.ID)
	if err != nil {
		return err
	}

	return s.writeRecord(filepath.Join(s.dir, name), encodeFileRecord(record), false)
}

// Destroy removes a session record by ID. Missing records are not an error.
func (s *Store) Destroy(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return session.ErrStore.Wrap(err)
	}

	name, err := recordName(id)
	if err != nil {
		return err
	}

	err = os.Remove(filepath.Join(s.dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return storeErr("destroy", err)
	}

	return nil
}

// GC removes expired and corrupt session files and returns the number
// removed. Unknown files in the directory are left alone.
func (s *Store) GC(ctx context.Context, now time.Time, idleTimeout time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}

		return 0, storeErr("list directory", err)
	}

	removed := 0

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return removed, session.ErrStore.Wrap(err)
		}

		if entry.IsDir() || !recordFileName.MatchString(entry.Name()) {
			continue
		}

		remove, err := s.gcEntry(filepath.Join(s.dir, entry.Name()), now, idleTimeout)
		if err != nil {
			return removed, err
		}

		if remove {
			removed++
		}
	}

	return removed, nil
}

func (s *Store) gcEntry(path string, now time.Time, idleTimeout time.Duration) (bool, error) {
	record, err := s.readRecord(path)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return false, nil
		}

		if errors.Is(err, session.ErrCorrupt) || errors.Is(err, session.ErrTooLarge) {
			return true, removeIfPresent(path)
		}

		return false, err
	}

	if record.Expired(now, idleTimeout) {
		return true, removeIfPresent(path)
	}

	return false, nil
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return storeErr("gc remove", err)
	}

	return nil
}

func (s *Store) writeRecord(path string, record fileRecord, create bool) error {
	data, err := encodeRecord(record, s.maxBytes)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(s.dir, ".tmp-*")
	if err != nil {
		return storeErr("create temp file", err)
	}

	tmpPath := tmp.Name()
	cleanup := true

	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(fileMode); err != nil {
		_ = tmp.Close()

		return storeErr("secure temp file", err)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()

		return storeErr("write temp file", err)
	}

	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()

		return storeErr("sync temp file", err)
	}

	if err := tmp.Close(); err != nil {
		return storeErr("close temp file", err)
	}

	if create {
		if err := os.Link(tmpPath, path); err != nil {
			if errors.Is(err, os.ErrExist) {
				return session.ErrExists
			}

			return storeErr("create session file", err)
		}

		return nil
	}

	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return session.ErrNotFound
		}

		return storeErr("stat session file", err)
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return session.ErrCorrupt
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return storeErr("replace session file", err)
	}

	cleanup = false

	return nil
}

func (s *Store) readRecord(path string) (session.Record, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return session.Record{}, session.ErrNotFound
		}

		return session.Record{}, storeErr("stat session file", err)
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return session.Record{}, session.ErrCorrupt
	}

	if info.Size() > s.maxBytes {
		return session.Record{}, session.ErrTooLarge
	}

	file, err := openNoFollow(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return session.Record{}, session.ErrNotFound
		}

		return session.Record{}, storeErr("open session file", err)
	}

	defer func() { _ = file.Close() }()

	opened, err := file.Stat()
	if err != nil {
		return session.Record{}, storeErr("stat opened session file", err)
	}

	if !opened.Mode().IsRegular() {
		return session.Record{}, session.ErrCorrupt
	}

	data, err := io.ReadAll(io.LimitReader(file, s.maxBytes+1))
	if err != nil {
		return session.Record{}, storeErr("read session file", err)
	}

	if int64(len(data)) > s.maxBytes {
		return session.Record{}, session.ErrTooLarge
	}

	return decodeRecord(data)
}

type fileRecord struct {
	Version    int    `json:"v"`
	Data       []byte `json:"data"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	ExpiresAt  int64  `json:"expires_at"`
}

func encodeFileRecord(record session.Record) fileRecord {
	return fileRecord{
		Version:    recordVersion,
		Data:       record.Data,
		CreatedAt:  encodeTime(record.CreatedAt),
		LastSeenAt: encodeTime(record.LastSeenAt),
		ExpiresAt:  encodeTime(record.ExpiresAt),
	}
}

func encodeRecord(record fileRecord, maxBytes int64) ([]byte, error) {
	data, err := json.Marshal(record)
	if err != nil {
		return nil, session.ErrCorrupt.Wrap(err)
	}

	if int64(len(data)) > maxBytes {
		return nil, session.ErrTooLarge
	}

	return data, nil
}

func decodeRecord(data []byte) (session.Record, error) {
	var stored fileRecord
	if err := json.Unmarshal(data, &stored); err != nil {
		return session.Record{}, session.ErrCorrupt.Wrap(err)
	}

	if stored.Version != recordVersion {
		return session.Record{}, session.ErrCorrupt
	}

	return session.Record{
		Data:       stored.Data,
		CreatedAt:  decodeTime(stored.CreatedAt),
		LastSeenAt: decodeTime(stored.LastSeenAt),
		ExpiresAt:  decodeTime(stored.ExpiresAt),
	}, nil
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

func recordName(id string) (string, error) {
	if err := session.ValidateID(id); err != nil {
		return "", err
	}

	sum := sha256.Sum256([]byte(id))

	return hex.EncodeToString(sum[:]) + ".json", nil
}

func storeErr(operation string, err error) error {
	return session.ErrStore.Wrap(fmt.Errorf("session/file %s: %w", operation, err))
}

var _ session.Store = (*Store)(nil)
