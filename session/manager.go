package session

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/jordanbrauer/hex/errors"
)

const payloadVersion = 1

type payload struct {
	Version int            `json:"v"`
	Values  map[string]any `json:"values"`
}

// Session is one server-side session. Values and timestamps are guarded by an
// internal mutex, so a Session may be read and mutated safely across
// goroutines. Persistence is explicit: call Manager.Save after mutating a
// session, or Manager.Create/Manager.Regenerate to persist lifecycle changes.
type Session struct {
	mu sync.RWMutex

	id         string
	createdAt  time.Time
	lastSeenAt time.Time
	expiresAt  time.Time
	values     map[string]any
}

// ID returns the session's opaque identifier.
func (s *Session) ID() string {
	if s == nil {
		return ""
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.id
}

// CreatedAt returns when the session was created.
func (s *Session) CreatedAt() time.Time {
	if s == nil {
		return time.Time{}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.createdAt
}

// LastSeenAt returns the most recent successful load or save time.
func (s *Session) LastSeenAt() time.Time {
	if s == nil {
		return time.Time{}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.lastSeenAt
}

// ExpiresAt returns the session's absolute expiry time.
func (s *Session) ExpiresAt() time.Time {
	if s == nil {
		return time.Time{}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.expiresAt
}

// Get returns the value stored at key. Loaded values use generic JSON types.
// Generic JSON maps and slices are returned as copies.
func (s *Session) Get(key string) (any, bool) {
	if s == nil {
		return nil, false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	value, ok := s.values[key]

	return cloneValue(value), ok
}

// Set stores value at key. Keys must be 1-128 bytes and non-empty. The value
// must be JSON-serializable; unsupported values return ErrInvalidValue. Values
// are not copied beyond their Go representation until Save encodes them.
func (s *Session) Set(key string, value any) error {
	if s == nil {
		return ErrInvalid
	}

	if !validKey(key) {
		return ErrInvalidKey
	}

	if _, err := json.Marshal(value); err != nil {
		return ErrInvalidValue.Wrap(err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.values == nil {
		s.values = make(map[string]any)
	}

	s.values[key] = value

	return nil
}

// Delete removes key from the session. Removing a missing key is a no-op.
func (s *Session) Delete(key string) {
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.values, key)
}

// Clear removes every value from the session.
func (s *Session) Clear() {
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.values = make(map[string]any)
}

// Len returns the number of values in the session.
func (s *Session) Len() int {
	if s == nil {
		return 0
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.values)
}

// Values returns a copy of the session's values. Nested generic JSON maps
// (map[string]any, map[string]string) and slices ([]any, []string) are copied
// so mutations do not affect the session; other composite Go values are
// returned as stored until Save encodes them.
func (s *Session) Values() map[string]any {
	if s == nil {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make(map[string]any, len(s.values))
	for key, value := range s.values {
		out[key] = cloneValue(value)
	}

	return out
}

// Manager creates, loads, saves, rotates, and destroys sessions through a
// Store. A Manager is immutable after construction and safe for concurrent
// use. Concurrent saves of the same session follow last-write-wins semantics.
type Manager struct {
	store Store
	opts  Options
}

// New builds a Manager over store. Nil store or invalid options return
// ErrInvalidConfig. Zero option values select package defaults; the Manager
// copies the normalized options.
func New(store Store, opts Options) (*Manager, error) {
	if store == nil {
		return nil, ErrInvalidConfig.With("field", "store")
	}

	normalized, err := opts.normalize()
	if err != nil {
		return nil, err
	}

	return &Manager{store: store, opts: normalized}, nil
}

// Store returns the underlying Store.
func (m *Manager) Store() Store {
	if m == nil {
		return nil
	}

	return m.store
}

// Options returns a copy of the normalized options.
func (m *Manager) Options() Options {
	if m == nil {
		return Options{}
	}

	return m.opts
}

// Create generates a new opaque session ID, fixes its absolute expiry, and
// persists an empty session through the store.
func (m *Manager) Create(ctx context.Context) (*Session, error) {
	if m == nil || m.store == nil {
		return nil, ErrInvalidConfig
	}

	now := m.now()
	values := make(map[string]any)

	data, err := encodeValues(values, m.opts)
	if err != nil {
		return nil, err
	}

	for attempt := 0; attempt < 3; attempt++ {
		id, err := NewID()
		if err != nil {
			return nil, err
		}

		record := Record{
			ID:         id,
			Data:       data,
			CreatedAt:  now,
			LastSeenAt: now,
			ExpiresAt:  now.Add(m.opts.Lifetime),
		}

		err = m.store.Create(ctx, record)
		if errors.Is(err, ErrExists) {
			continue
		}

		if err != nil {
			return nil, mapStoreError(err)
		}

		return &Session{
			id:         id,
			createdAt:  now,
			lastSeenAt: now,
			expiresAt:  now.Add(m.opts.Lifetime),
			values:     values,
		}, nil
	}

	return nil, ErrRandom
}

// Load reads a session by ID, deletes it when expired or corrupt, refreshes
// its idle deadline, and returns the decoded session.
func (m *Manager) Load(ctx context.Context, id string) (*Session, error) {
	if m == nil || m.store == nil {
		return nil, ErrInvalidConfig
	}

	if err := ValidateID(id); err != nil {
		return nil, err
	}

	record, err := m.store.Load(ctx, id)
	if err != nil {
		if errors.Is(err, ErrCorrupt) || errors.Is(err, ErrTooLarge) {
			_ = m.store.Destroy(ctx, id)
		}

		return nil, mapStoreError(err)
	}

	now := m.now()
	if record.Expired(now, m.opts.IdleTimeout) {
		_ = m.store.Destroy(ctx, id)

		return nil, ErrExpired
	}

	values, err := decodeValues(record.Data, m.opts)
	if err != nil {
		_ = m.store.Destroy(ctx, id)

		return nil, err
	}

	record.ID = id
	touched := record
	touched.LastSeenAt = now

	if err := m.store.Save(ctx, touched); err != nil {
		return nil, mapStoreError(err)
	}

	return &Session{
		id:         id,
		createdAt:  record.CreatedAt,
		lastSeenAt: now,
		expiresAt:  record.ExpiresAt,
		values:     values,
	}, nil
}

// Save validates bounds, updates the session's idle timestamp, and persists
// the encoded values. Saving an expired session destroys it and returns
// ErrExpired. Saving a session whose record was destroyed concurrently
// returns ErrNotFound.
func (m *Manager) Save(ctx context.Context, sess *Session) error {
	if m == nil || m.store == nil {
		return ErrInvalidConfig
	}

	if sess == nil {
		return ErrInvalid
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()

	if err := ValidateID(sess.id); err != nil {
		return err
	}

	if sess.values == nil {
		sess.values = make(map[string]any)
	}

	now := m.now()
	check := Record{
		CreatedAt:  sess.createdAt,
		LastSeenAt: sess.lastSeenAt,
		ExpiresAt:  sess.expiresAt,
	}

	if check.Expired(now, m.opts.IdleTimeout) {
		_ = m.store.Destroy(ctx, sess.id)

		return ErrExpired
	}

	data, err := encodeValues(sess.values, m.opts)
	if err != nil {
		return err
	}

	record := Record{
		ID:         sess.id,
		Data:       data,
		CreatedAt:  sess.createdAt,
		LastSeenAt: now,
		ExpiresAt:  sess.expiresAt,
	}

	if err := m.store.Save(ctx, record); err != nil {
		return mapStoreError(err)
	}

	sess.lastSeenAt = now

	return nil
}

// Regenerate rotates a session's ID while preserving its values, creation
// time, and absolute expiry. The old ID is destroyed so a fixed or leaked ID
// cannot be reused, and the session's new record is created before the old
// one is removed. If rotation fails, the old ID remains valid and the new
// record is rolled back.
func (m *Manager) Regenerate(ctx context.Context, sess *Session) error {
	if m == nil || m.store == nil {
		return ErrInvalidConfig
	}

	if sess == nil {
		return ErrInvalid
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()

	if err := ValidateID(sess.id); err != nil {
		return err
	}

	oldID := sess.id
	now := m.now()

	existing, err := m.store.Load(ctx, oldID)
	if err != nil {
		return mapStoreError(err)
	}

	if existing.Expired(now, m.opts.IdleTimeout) || (Record{
		CreatedAt:  sess.createdAt,
		LastSeenAt: sess.lastSeenAt,
		ExpiresAt:  sess.expiresAt,
	}).Expired(now, m.opts.IdleTimeout) {
		_ = m.store.Destroy(ctx, oldID)

		return ErrExpired
	}

	if sess.values == nil {
		sess.values = make(map[string]any)
	}

	data, err := encodeValues(sess.values, m.opts)
	if err != nil {
		return err
	}

	newID, err := m.createRotated(ctx, oldID, data, sess, now)
	if err != nil {
		return err
	}

	if err := m.store.Destroy(ctx, oldID); err != nil {
		_ = m.store.Destroy(ctx, newID)

		return mapStoreError(err)
	}

	sess.id = newID
	sess.lastSeenAt = now

	return nil
}

func (m *Manager) createRotated(ctx context.Context, oldID string, data []byte, sess *Session, now time.Time) (string, error) {
	for attempt := 0; attempt < 3; attempt++ {
		newID, err := NewID()
		if err != nil {
			return "", err
		}

		if newID == oldID {
			continue
		}

		record := Record{
			ID:         newID,
			Data:       data,
			CreatedAt:  sess.createdAt,
			LastSeenAt: now,
			ExpiresAt:  sess.expiresAt,
		}

		err = m.store.Create(ctx, record)
		if errors.Is(err, ErrExists) {
			continue
		}

		if err != nil {
			return "", mapStoreError(err)
		}

		return newID, nil
	}

	return "", ErrRandom
}

// Destroy removes a session by ID. Destroying a missing session is not an
// error.
func (m *Manager) Destroy(ctx context.Context, id string) error {
	if m == nil || m.store == nil {
		return ErrInvalidConfig
	}

	if err := ValidateID(id); err != nil {
		return err
	}

	return mapStoreError(m.store.Destroy(ctx, id))
}

// GC removes expired sessions using the current clock and idle timeout and
// returns the number removed.
func (m *Manager) GC(ctx context.Context) (int, error) {
	if m == nil || m.store == nil {
		return 0, ErrInvalidConfig
	}

	count, err := m.store.GC(ctx, m.now(), m.opts.IdleTimeout)
	if err != nil {
		return count, mapStoreError(err)
	}

	return count, nil
}

func (m *Manager) now() time.Time {
	return m.opts.Clock()
}

func encodeValues(values map[string]any, opts Options) ([]byte, error) {
	if len(values) > opts.MaxValues {
		return nil, ErrTooManyValues
	}

	for key := range values {
		if !validKey(key) {
			return nil, ErrInvalidKey
		}
	}

	if values == nil {
		values = map[string]any{}
	}

	data, err := json.Marshal(payload{Version: payloadVersion, Values: values})
	if err != nil {
		return nil, ErrInvalidValue.Wrap(err)
	}

	if len(data) > opts.MaxBytes {
		return nil, ErrTooLarge
	}

	return data, nil
}

func decodeValues(data []byte, opts Options) (map[string]any, error) {
	if len(data) > opts.MaxBytes {
		return nil, ErrTooLarge
	}

	var decoded payload
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, ErrCorrupt.Wrap(err)
	}

	if decoded.Version != payloadVersion || decoded.Values == nil {
		return nil, ErrCorrupt
	}

	if len(decoded.Values) > opts.MaxValues {
		return nil, ErrTooManyValues
	}

	for key := range decoded.Values {
		if !validKey(key) {
			return nil, ErrCorrupt
		}
	}

	return decoded.Values, nil
}

func validKey(key string) bool {
	return key != "" && len(key) <= 128
}

func mapStoreError(err error) error {
	if err == nil {
		return nil
	}

	if strings.HasPrefix(string(errors.CodeOf(err)), "session.") {
		return err
	}

	return ErrStore.Wrap(err)
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, nested := range typed {
			out[key] = cloneValue(nested)
		}

		return out
	case []any:
		out := make([]any, len(typed))
		for i, nested := range typed {
			out[i] = cloneValue(nested)
		}

		return out
	case map[string]string:
		out := make(map[string]string, len(typed))
		for key, nested := range typed {
			out[key] = nested
		}

		return out
	case []string:
		return append([]string(nil), typed...)
	default:
		return value
	}
}
