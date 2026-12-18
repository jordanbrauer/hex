package session_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/session"
)

type localStore struct {
	mu             sync.Mutex
	records        map[string]session.Record
	destroyFailure int
}

func newLocalStore() *localStore {
	return &localStore{records: make(map[string]session.Record)}
}

func (s *localStore) Create(_ context.Context, record session.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.records[record.ID]; exists {
		return session.ErrExists
	}

	s.records[record.ID] = cloneRecord(record)

	return nil
}

func (s *localStore) Load(_ context.Context, id string) (session.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.records[id]
	if !ok {
		return session.Record{}, session.ErrNotFound
	}

	return cloneRecord(record), nil
}

func (s *localStore) Save(_ context.Context, record session.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.records[record.ID]; !exists {
		return session.ErrNotFound
	}

	s.records[record.ID] = cloneRecord(record)

	return nil
}

func (s *localStore) Destroy(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.destroyFailure > 0 {
		s.destroyFailure--
		return session.ErrStore.Wrap(errors.New("injected destroy failure"))
	}

	delete(s.records, id)

	return nil
}

func (s *localStore) GC(_ context.Context, now time.Time, idleTimeout time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	removed := 0

	for id, record := range s.records {
		if record.Expired(now, idleTimeout) {
			delete(s.records, id)
			removed++
		}
	}

	return removed, nil
}

func (s *localStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.records)
}

func (s *localStore) put(record session.Record) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.records[record.ID] = cloneRecord(record)
}

func (s *localStore) get(id string) (session.Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.records[id]

	return cloneRecord(record), ok
}

func cloneRecord(record session.Record) session.Record {
	record.Data = append([]byte(nil), record.Data...)

	return record
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(start time.Time) *fakeClock {
	return &fakeClock{now: start}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

func newID(t *testing.T) string {
	t.Helper()

	id, err := session.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}

	return id
}

func TestNewID_producesOpaqueRandomIDs(t *testing.T) {
	seen := make(map[string]struct{}, 256)

	for i := 0; i < 256; i++ {
		id, err := session.NewID()
		if err != nil {
			t.Fatalf("NewID: %v", err)
		}

		if err := session.ValidateID(id); err != nil {
			t.Fatalf("ValidateID(%q): %v", id, err)
		}

		if len(id) != 43 {
			t.Fatalf("len(id) = %d, want 43 base64url characters", len(id))
		}

		if _, duplicate := seen[id]; duplicate {
			t.Fatalf("duplicate ID generated: %q", id)
		}

		seen[id] = struct{}{}
	}
}

func TestValidateID_rejectsMalformedAndTraversalInputs(t *testing.T) {
	valid := newID(t)

	if err := session.ValidateID(valid); err != nil {
		t.Fatalf("ValidateID(valid): %v", err)
	}

	for _, id := range []string{
		"",
		"abc",
		"../escape",
		"../../etc/passwd",
		valid + "x",
		"not-base64url-not-base64url-not-base64url!",
	} {
		err := session.ValidateID(id)
		if !errors.Is(err, session.ErrInvalidID) {
			t.Errorf("ValidateID(%q) = %v, want ErrInvalidID", id, err)
		}

		if code := hexerrors.CodeOf(err); code != "session.invalid_id" {
			t.Errorf("ValidateID(%q) code = %q, want session.invalid_id", id, code)
		}
	}
}

func TestManager_createLoadSaveDestroyLifecycle(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(start)
	store := newLocalStore()

	manager, err := session.New(store, session.Options{
		Lifetime:    2 * time.Hour,
		IdleTimeout: 20 * time.Minute,
		Clock:       clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := session.ValidateID(sess.ID()); err != nil {
		t.Fatalf("created ID invalid: %v", err)
	}

	if !sess.CreatedAt().Equal(start) || !sess.LastSeenAt().Equal(start) {
		t.Errorf("timestamps = created %v lastSeen %v, want %v", sess.CreatedAt(), sess.LastSeenAt(), start)
	}

	if want := start.Add(2 * time.Hour); !sess.ExpiresAt().Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", sess.ExpiresAt(), want)
	}

	if err := sess.Set("user_id", "42"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := sess.Set("flash", map[string]any{"message": "saved"}); err != nil {
		t.Fatalf("Set(flash): %v", err)
	}

	clock.Advance(5 * time.Minute)

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if !sess.LastSeenAt().Equal(start.Add(5 * time.Minute)) {
		t.Errorf("LastSeenAt after Save = %v, want %v", sess.LastSeenAt(), start.Add(5*time.Minute))
	}

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, ok := loaded.Get("user_id"); !ok || got != "42" {
		t.Errorf("Get(user_id) = %v, %v; want 42, true", got, ok)
	}

	flash, ok := loaded.Get("flash")
	if !ok {
		t.Fatal("Get(flash) missing")
	}

	flashMap, ok := flash.(map[string]any)
	if !ok || flashMap["message"] != "saved" {
		t.Errorf("Get(flash) = %#v, want map with message saved", flash)
	}

	if loaded.Len() != 2 {
		t.Errorf("Len = %d, want 2", loaded.Len())
	}

	loaded.Delete("flash")
	loaded.Clear()
	loaded.Delete("missing")

	if loaded.Len() != 0 {
		t.Errorf("Len after Clear = %d, want 0", loaded.Len())
	}

	if err := manager.Destroy(ctx, sess.ID()); err != nil {
		t.Fatalf("Destroy: %v", err)
	}

	if _, err := manager.Load(ctx, sess.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load after Destroy = %v, want ErrNotFound", err)
	}

	if err := manager.Destroy(ctx, sess.ID()); err != nil {
		t.Errorf("second Destroy = %v, want nil (idempotent)", err)
	}

	if err := manager.Save(ctx, sess); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Save after Destroy = %v, want ErrNotFound", err)
	}
}

func TestManager_valuesAreBoundedAndCorruptionIsHandled(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	store := newLocalStore()

	manager, err := session.New(store, session.Options{
		MaxBytes:  64,
		MaxValues: 2,
		Clock:     clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("", "value"); !errors.Is(err, session.ErrInvalidKey) {
		t.Errorf("Set(empty key) = %v, want ErrInvalidKey", err)
	}

	if err := sess.Set(string(make([]byte, 129)), "value"); !errors.Is(err, session.ErrInvalidKey) {
		t.Errorf("Set(long key) = %v, want ErrInvalidKey", err)
	}

	if err := sess.Set("fn", func() {}); !errors.Is(err, session.ErrInvalidValue) {
		t.Errorf("Set(func) = %v, want ErrInvalidValue", err)
	}

	if err := sess.Set("a", "1"); err != nil {
		t.Fatalf("Set(a): %v", err)
	}

	if err := sess.Set("b", "2"); err != nil {
		t.Fatalf("Set(b): %v", err)
	}

	if err := sess.Set("c", "3"); err != nil {
		t.Fatalf("Set(c): %v", err)
	}

	if err := manager.Save(ctx, sess); !errors.Is(err, session.ErrTooManyValues) {
		t.Errorf("Save over MaxValues = %v, want ErrTooManyValues", err)
	}

	sess.Delete("c")

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save within limits: %v", err)
	}

	if err := sess.Set("a", string(make([]byte, 64))); err != nil {
		t.Fatalf("Set(big): %v", err)
	}

	if err := manager.Save(ctx, sess); !errors.Is(err, session.ErrTooLarge) {
		t.Errorf("Save over MaxBytes = %v, want ErrTooLarge", err)
	}

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if loaded.Len() != 2 {
		t.Errorf("loaded Len = %d, want 2", loaded.Len())
	}

	if got, ok := loaded.Get("a"); !ok || got != "1" {
		t.Errorf("loaded a = %v, %v; want original 1, true (failed save must not persist)", got, ok)
	}

	corruptID := newID(t)
	store.put(session.Record{
		ID:         corruptID,
		Data:       []byte("{not-json"),
		CreatedAt:  clock.Now(),
		LastSeenAt: clock.Now(),
		ExpiresAt:  clock.Now().Add(time.Hour),
	})

	if _, err := manager.Load(ctx, corruptID); !errors.Is(err, session.ErrCorrupt) {
		t.Errorf("Load(corrupt) = %v, want ErrCorrupt", err)
	}

	if _, ok := store.get(corruptID); ok {
		t.Error("corrupt session record was not destroyed")
	}
}

func TestManager_expiryHonoursAbsoluteLifetimeAndIdleTouch(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(start)
	store := newLocalStore()

	manager, err := session.New(store, session.Options{
		Lifetime:    time.Hour,
		IdleTimeout: 10 * time.Minute,
		Clock:       clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	clock.Advance(9 * time.Minute)

	if _, err := manager.Load(ctx, sess.ID()); err != nil {
		t.Fatalf("Load at 9m: %v", err)
	}

	// 18 minutes after creation, but only 9 minutes after the last touch.
	// This succeeds only if Load persisted the refreshed LastSeenAt.
	clock.Advance(9 * time.Minute)

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load at 18m: %v", err)
	}

	if !loaded.LastSeenAt().Equal(start.Add(18 * time.Minute)) {
		t.Errorf("LastSeenAt = %v, want %v", loaded.LastSeenAt(), start.Add(18*time.Minute))
	}

	clock.Advance(10 * time.Minute)

	if _, err := manager.Load(ctx, sess.ID()); !errors.Is(err, session.ErrExpired) {
		t.Errorf("Load after idle timeout = %v, want ErrExpired", err)
	}

	if _, err := manager.Load(ctx, sess.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load expired session again = %v, want ErrNotFound after deletion", err)
	}

	absolute, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(absolute): %v", err)
	}

	for elapsed := 5 * time.Minute; elapsed < time.Hour; elapsed += 5 * time.Minute {
		clock.Advance(5 * time.Minute)

		if _, err := manager.Load(ctx, absolute.ID()); err != nil {
			t.Fatalf("Load at %v: %v", elapsed+5*time.Minute, err)
		}
	}

	// Advancing from 55m to exactly 60m reaches the absolute boundary.
	clock.Advance(5 * time.Minute)

	if _, err := manager.Load(ctx, absolute.ID()); !errors.Is(err, session.ErrExpired) {
		t.Errorf("Load at absolute lifetime = %v, want ErrExpired", err)
	}
}

func TestManager_saveAndRegenerateExpiredSessionsFailClosed(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(start)
	store := newLocalStore()

	manager, err := session.New(store, session.Options{
		Lifetime:    time.Hour,
		IdleTimeout: 10 * time.Minute,
		Clock:       clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	toSave, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(toSave): %v", err)
	}

	toRotate, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(toRotate): %v", err)
	}

	clock.Advance(11 * time.Minute)

	if err := manager.Save(ctx, toSave); !errors.Is(err, session.ErrExpired) {
		t.Errorf("Save(expired) = %v, want ErrExpired", err)
	}

	if _, err := manager.Load(ctx, toSave.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load(expired save target) = %v, want ErrNotFound (deleted)", err)
	}

	if err := manager.Regenerate(ctx, toRotate); !errors.Is(err, session.ErrExpired) {
		t.Errorf("Regenerate(expired) = %v, want ErrExpired", err)
	}

	if _, err := manager.Load(ctx, toRotate.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load(expired regenerate target) = %v, want ErrNotFound (deleted)", err)
	}

	if err := manager.Save(ctx, nil); !errors.Is(err, session.ErrInvalid) {
		t.Errorf("Save(nil) = %v, want ErrInvalid", err)
	}

	if err := manager.Regenerate(ctx, nil); !errors.Is(err, session.ErrInvalid) {
		t.Errorf("Regenerate(nil) = %v, want ErrInvalid", err)
	}

	var nilSession *session.Session
	if _, ok := nilSession.Get("k"); ok {
		t.Error("nil Session.Get returned ok")
	}

	if err := nilSession.Set("k", "v"); !errors.Is(err, session.ErrInvalid) {
		t.Errorf("nil Session.Set = %v, want ErrInvalid", err)
	}
}

func TestManager_rejectsMalformedStoredPayloadsAndDeletesThem(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	store := newLocalStore()

	manager, err := session.New(store, session.Options{
		MaxBytes:  64,
		MaxValues: 1,
		Clock:     clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	cases := []struct {
		name string
		data string
		want error
	}{
		{"unknown version", `{"v":2,"values":{}}`, session.ErrCorrupt},
		{"missing values", `{"v":1,"values":null}`, session.ErrCorrupt},
		{"too many values", `{"v":1,"values":{"a":1,"b":2}}`, session.ErrTooManyValues},
		{"too large", `{"v":1,"values":{"a":"` + string(make([]byte, 80)) + `"}}`, session.ErrTooLarge},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := newID(t)
			store.put(session.Record{
				ID:         id,
				Data:       []byte(tc.data),
				CreatedAt:  clock.Now(),
				LastSeenAt: clock.Now(),
				ExpiresAt:  clock.Now().Add(time.Hour),
			})

			if _, err := manager.Load(ctx, id); !errors.Is(err, tc.want) {
				t.Errorf("Load(%s) = %v, want %v", tc.name, err, tc.want)
			}

			if _, ok := store.get(id); ok {
				t.Errorf("%s record was not destroyed", tc.name)
			}
		})
	}
}

func TestManager_regenerateRotatesIDPreservesStateAndInvalidatesOld(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(start)
	store := newLocalStore()

	manager, err := session.New(store, session.Options{Clock: clock.Now})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("user_id", "7"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	oldID := sess.ID()
	oldCreated := sess.CreatedAt()
	oldExpires := sess.ExpiresAt()

	clock.Advance(time.Minute)

	if err := manager.Regenerate(ctx, sess); err != nil {
		t.Fatalf("Regenerate: %v", err)
	}

	newID := sess.ID()
	if newID == oldID {
		t.Fatal("Regenerate kept the same session ID")
	}

	if err := session.ValidateID(newID); err != nil {
		t.Fatalf("new ID invalid: %v", err)
	}

	if _, err := manager.Load(ctx, oldID); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load(old ID) = %v, want ErrNotFound (fixation resistance)", err)
	}

	loaded, err := manager.Load(ctx, newID)
	if err != nil {
		t.Fatalf("Load(new ID): %v", err)
	}

	if got, ok := loaded.Get("user_id"); !ok || got != "7" {
		t.Errorf("Get(user_id) after regenerate = %v, %v; want 7, true", got, ok)
	}

	if !loaded.CreatedAt().Equal(oldCreated) || !loaded.ExpiresAt().Equal(oldExpires) {
		t.Errorf("timestamps changed on regenerate: created %v expires %v, want %v and %v",
			loaded.CreatedAt(), loaded.ExpiresAt(), oldCreated, oldExpires)
	}

	destroyed, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(destroyed): %v", err)
	}

	if err := manager.Destroy(ctx, destroyed.ID()); err != nil {
		t.Fatalf("Destroy: %v", err)
	}

	if err := manager.Regenerate(ctx, destroyed); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Regenerate(destroyed) = %v, want ErrNotFound", err)
	}
}

func TestManager_regenerateRollsBackNewRecordWhenOldDestroyFails(t *testing.T) {
	ctx := context.Background()
	store := newLocalStore()
	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	oldID := sess.ID()
	store.destroyFailure = 1

	if err := manager.Regenerate(ctx, sess); !errors.Is(err, session.ErrStore) {
		t.Fatalf("Regenerate with failing destroy = %v, want ErrStore", err)
	}

	if sess.ID() != oldID {
		t.Errorf("session ID = %q, want old %q after failed rotate", sess.ID(), oldID)
	}

	if _, err := manager.Load(ctx, oldID); err != nil {
		t.Errorf("old session missing after failed rotate: %v", err)
	}

	if store.count() != 1 {
		t.Errorf("store records = %d, want 1 (new record rolled back)", store.count())
	}
}

func TestManager_gcRemovesExpiredAndIdleSessions(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock := newFakeClock(start)
	store := newLocalStore()

	manager, err := session.New(store, session.Options{
		Lifetime:    30 * time.Minute,
		IdleTimeout: 10 * time.Minute,
		Clock:       clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	active, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(active): %v", err)
	}

	clock.Advance(5 * time.Minute)

	if removed, err := manager.GC(ctx); err != nil || removed != 0 {
		t.Fatalf("GC at 5m = %d, %v; want 0, nil", removed, err)
	}

	clock.Advance(6 * time.Minute)

	if removed, err := manager.GC(ctx); err != nil || removed != 1 {
		t.Fatalf("GC after idle timeout = %d, %v; want 1, nil", removed, err)
	}

	if _, err := manager.Load(ctx, active.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load(active) after GC = %v, want ErrNotFound", err)
	}

	absolute, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(absolute): %v", err)
	}

	// Keep the session active by touching it every 8 minutes (inside the
	// 10m idle timeout), then cross the 30m absolute lifetime with a 7m gap.
	for i := 0; i < 3; i++ {
		clock.Advance(8 * time.Minute)

		if _, err := manager.Load(ctx, absolute.ID()); err != nil {
			t.Fatalf("Load touch %d: %v", i, err)
		}
	}

	clock.Advance(7 * time.Minute)

	if removed, err := manager.GC(ctx); err != nil || removed != 1 {
		t.Fatalf("GC after absolute expiry = %d, %v; want 1, nil", removed, err)
	}
}

//nolint:gocognit // concurrent worker orchestration asserts independent failure paths.
func TestManager_concurrentUseIsSafe(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	store := newLocalStore()

	manager, err := session.New(store, session.Options{
		Lifetime:    time.Hour,
		IdleTimeout: time.Hour,
		Clock:       clock.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	const workers = 24

	errs := make(chan error, workers)
	var wg sync.WaitGroup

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

	if store.count() != 0 {
		t.Errorf("store records = %d, want 0 after all workers destroyed", store.count())
	}
}

func TestManager_rejectsMissingStoreAndInvalidOptions(t *testing.T) {
	if _, err := session.New(nil, session.Options{}); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("New(nil store) = %v, want ErrInvalidConfig", err)
	}

	for name, opts := range map[string]session.Options{
		"negative lifetime":  {Lifetime: -time.Second},
		"negative idle":      {IdleTimeout: -time.Second},
		"negative max bytes": {MaxBytes: -1},
		"negative max vals":  {MaxValues: -1},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := session.New(newLocalStore(), opts); !errors.Is(err, session.ErrInvalidConfig) {
				t.Errorf("New(%s) = %v, want ErrInvalidConfig", name, err)
			}
		})
	}

	manager, err := session.New(newLocalStore(), session.Options{})
	if err != nil {
		t.Fatalf("New(defaults): %v", err)
	}

	opts := manager.Options()
	if opts.Lifetime != session.DefaultLifetime ||
		opts.IdleTimeout != session.DefaultIdleTimeout ||
		opts.MaxBytes != session.DefaultMaxBytes ||
		opts.MaxValues != session.DefaultMaxValues ||
		opts.Clock == nil {
		t.Errorf("normalized options = %+v, want package defaults", opts)
	}

	if manager.Store() == nil {
		t.Error("Store() = nil, want underlying store")
	}
}

func TestCookieConfig_defaultsAreSecureAndValidated(t *testing.T) {
	cfg := session.DefaultCookieConfig()

	if cfg.Name != session.DefaultCookieName || cfg.Path != "/" ||
		!cfg.Secure || !cfg.HTTPOnly || cfg.SameSite != session.SameSiteLax {
		t.Fatalf("DefaultCookieConfig() = %+v, want secure lax defaults", cfg)
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate(default) = %v", err)
	}

	invalid := map[string]session.CookieConfig{
		"empty name":        {Name: "", Path: "/", Secure: true, SameSite: session.SameSiteLax},
		"bad name":          {Name: "bad;name", Path: "/", Secure: true, SameSite: session.SameSiteLax},
		"bad path":          {Name: "hex", Path: "relative", Secure: true, SameSite: session.SameSiteLax},
		"bad samesite":      {Name: "hex", Path: "/", Secure: true, SameSite: "always"},
		"none insecure":     {Name: "hex", Path: "/", Secure: false, SameSite: session.SameSiteNone},
		"host prefix":       {Name: "__Host-hex", Path: "/", Domain: "example.com", Secure: true, SameSite: session.SameSiteLax},
		"domain with space": {Name: "hex", Path: "/", Domain: "bad domain", Secure: true, SameSite: session.SameSiteLax},
	}

	for name, cfg := range invalid {
		t.Run(name, func(t *testing.T) {
			err := cfg.Validate()
			if !errors.Is(err, session.ErrInvalidConfig) {
				t.Errorf("Validate(%s) = %v, want ErrInvalidConfig", name, err)
			}
		})
	}

	hostPrefix := session.CookieConfig{
		Name:     "__Host-hex",
		Path:     "/",
		Secure:   true,
		HTTPOnly: true,
		SameSite: session.SameSiteNone,
	}

	if err := hostPrefix.Validate(); err != nil {
		t.Errorf("Validate(__Host- without domain) = %v, want nil", err)
	}
}
