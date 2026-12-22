// Package sessiontest is the shared contract suite for hex/session stores.
//
// External session stores validate themselves by calling Run from a test in
// their own package:
//
//	package redis_test
//
//	import (
//		"testing"
//
//		"github.com/jordanbrauer/hex/session"
//		"github.com/jordanbrauer/hex/session/redis"
//		"github.com/jordanbrauer/hex/session/sessiontest"
//	)
//
//	func TestContract(t *testing.T) {
//		sessiontest.Run(t, func(t *testing.T) session.Store {
//			s := redis.New(...)
//			t.Cleanup(s.Close)
//			return s
//		})
//	}
//
// The factory must return a fresh, empty store per call and register any
// cleanup on the provided t. The suite exercises only the exported
// session.Store and session.Manager surfaces.
package sessiontest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/session"
)

// Factory returns a fresh, empty session.Store for one subtest. It may
// register cleanup with t.
type Factory func(t *testing.T) session.Store

// Run executes the session store contract against stores created by newStore.
func Run(t *testing.T, newStore Factory) {
	t.Helper()

	t.Run("record lifecycle", func(t *testing.T) {
		testRecordLifecycle(t, newStore(t))
	})
	t.Run("rejects invalid ids", func(t *testing.T) {
		testInvalidIDs(t, newStore(t))
	})
	t.Run("gc removes expired and idle records", func(t *testing.T) {
		testStoreGC(t, newStore(t))
	})
	t.Run("manager create load save destroy", func(t *testing.T) {
		testManagerLifecycle(t, newStore(t))
	})
	t.Run("manager rotation invalidates old id", func(t *testing.T) {
		testManagerRegenerate(t, newStore(t))
	})
	t.Run("manager expiry honours lifetime and idle timeout", func(t *testing.T) {
		testManagerExpiry(t, newStore(t))
	})
	t.Run("manager enforces value bounds", func(t *testing.T) {
		testManagerBounds(t, newStore(t))
	})
	t.Run("concurrent store access is safe", func(t *testing.T) {
		testConcurrentStore(t, newStore(t))
	})
	t.Run("cookie config defaults and validation", func(t *testing.T) {
		testCookieConfig(t)
	})
	t.Run("record expired boundary semantics", func(t *testing.T) {
		testRecordExpired(t)
	})
}

func testRecordLifecycle(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	id := mustID(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	record := session.Record{
		ID:         id,
		Data:       []byte(`{"v":1}`),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(time.Hour),
	}

	if err := store.Create(ctx, record); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := store.Create(ctx, record); !errors.Is(err, session.ErrExists) {
		t.Errorf("duplicate Create error = %v, want session.ErrExists", err)
	}

	got, err := store.Load(ctx, id)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.ID != id || string(got.Data) != string(record.Data) {
		t.Errorf("Load = %+v, want id %q and data %q", got, id, record.Data)
	}

	if !got.CreatedAt.Equal(now) || !got.ExpiresAt.Equal(record.ExpiresAt) {
		t.Errorf("Load timestamps = (%v, %v), want (%v, %v)", got.CreatedAt, got.ExpiresAt, now, record.ExpiresAt)
	}

	record.Data = []byte(`{"v":2}`)
	record.LastSeenAt = now.Add(time.Minute)

	if err := store.Save(ctx, record); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err = store.Load(ctx, id)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}

	if string(got.Data) != `{"v":2}` {
		t.Errorf("Load after Save data = %q, want {\\\"v\\\":2}", got.Data)
	}

	if err := store.Destroy(ctx, id); err != nil {
		t.Fatalf("Destroy: %v", err)
	}

	if _, err := store.Load(ctx, id); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load destroyed error = %v, want session.ErrNotFound", err)
	}

	if err := store.Destroy(ctx, id); err != nil {
		t.Errorf("Destroy missing error = %v, want nil", err)
	}

	if _, err := store.Load(ctx, id); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load missing error = %v, want session.ErrNotFound", err)
	}

	missing := record
	missing.ID = mustID(t)

	if err := store.Save(ctx, missing); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Save missing error = %v, want session.ErrNotFound", err)
	}
}

func testInvalidIDs(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	now := time.Now().UTC()
	invalid := "not-a-valid-session-id"

	if err := store.Create(ctx, session.Record{ID: invalid, Data: []byte("x"), CreatedAt: now, LastSeenAt: now}); !errors.Is(err, session.ErrInvalidID) {
		t.Errorf("Create invalid ID error = %v, want session.ErrInvalidID", err)
	}

	if _, err := store.Load(ctx, invalid); !errors.Is(err, session.ErrInvalidID) {
		t.Errorf("Load invalid ID error = %v, want session.ErrInvalidID", err)
	}

	if err := store.Save(ctx, session.Record{ID: invalid, Data: []byte("x"), CreatedAt: now, LastSeenAt: now}); !errors.Is(err, session.ErrInvalidID) {
		t.Errorf("Save invalid ID error = %v, want session.ErrInvalidID", err)
	}

	if err := store.Destroy(ctx, invalid); !errors.Is(err, session.ErrInvalidID) {
		t.Errorf("Destroy invalid ID error = %v, want session.ErrInvalidID", err)
	}
}

func testStoreGC(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	expired := session.Record{
		ID: mustID(t), Data: []byte("x"),
		CreatedAt: now.Add(-2 * time.Hour), LastSeenAt: now, ExpiresAt: now.Add(-time.Minute),
	}
	idle := session.Record{
		ID: mustID(t), Data: []byte("x"),
		CreatedAt: now.Add(-2 * time.Hour), LastSeenAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour),
	}
	active := session.Record{
		ID: mustID(t), Data: []byte("x"),
		CreatedAt: now.Add(-time.Minute), LastSeenAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Hour),
	}

	for _, rec := range []session.Record{expired, idle, active} {
		if err := store.Create(ctx, rec); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	removed, err := store.GC(ctx, now, 30*time.Minute)
	if err != nil {
		t.Fatalf("GC: %v", err)
	}

	if removed < 2 {
		t.Errorf("GC removed = %d, want >= 2", removed)
	}

	for _, rec := range []session.Record{expired, idle} {
		if _, err := store.Load(ctx, rec.ID); !errors.Is(err, session.ErrNotFound) {
			t.Errorf("Load GC'd record error = %v, want session.ErrNotFound", err)
		}
	}

	if _, err := store.Load(ctx, active.ID); err != nil {
		t.Errorf("Load active record error = %v, want nil", err)
	}
}

func testManagerLifecycle(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("user", "alice"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := manager.Load(ctx, sess.ID())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	value, ok := loaded.Get("user")
	if !ok || value != "alice" {
		t.Errorf("loaded user = (%v, %v), want (alice, true)", value, ok)
	}

	if err := manager.Destroy(ctx, sess.ID()); err != nil {
		t.Fatalf("Destroy: %v", err)
	}

	if _, err := manager.Load(ctx, sess.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load destroyed error = %v, want session.ErrNotFound", err)
	}

	if _, err := manager.Load(ctx, "short"); !errors.Is(err, session.ErrInvalidID) {
		t.Errorf("Load invalid ID error = %v, want session.ErrInvalidID", err)
	}

	if err := manager.Save(ctx, nil); !errors.Is(err, session.ErrInvalid) {
		t.Errorf("Save nil error = %v, want session.ErrInvalid", err)
	}
}

func testManagerRegenerate(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("cart", "items"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}

	oldID := sess.ID()

	if err := manager.Regenerate(ctx, sess); err != nil {
		t.Fatalf("Regenerate: %v", err)
	}

	newID := sess.ID()
	if newID == oldID {
		t.Fatal("Regenerate reused the old ID")
	}

	if _, err := manager.Load(ctx, oldID); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load old ID error = %v, want session.ErrNotFound", err)
	}

	loaded, err := manager.Load(ctx, newID)
	if err != nil {
		t.Fatalf("Load new ID: %v", err)
	}

	if value, ok := loaded.Get("cart"); !ok || value != "items" {
		t.Errorf("loaded cart = (%v, %v), want (items, true)", value, ok)
	}
}

func testManagerExpiry(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	clock := func() time.Time { return now }

	manager, err := session.New(store, session.Options{
		Lifetime:    time.Hour,
		IdleTimeout: 10 * time.Minute,
		Clock:       clock,
	})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	t.Run("absolute lifetime", func(t *testing.T) {
		sess, err := manager.Create(ctx)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		now = now.Add(61 * time.Minute)

		if _, err := manager.Load(ctx, sess.ID()); !errors.Is(err, session.ErrExpired) {
			t.Errorf("Load expired error = %v, want session.ErrExpired", err)
		}

		if _, err := manager.Load(ctx, sess.ID()); !errors.Is(err, session.ErrNotFound) {
			t.Errorf("Load after expiry cleanup error = %v, want session.ErrNotFound", err)
		}
	})

	t.Run("idle timeout resets on load", func(t *testing.T) {
		now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

		sess, err := manager.Create(ctx)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}

		now = now.Add(5 * time.Minute)

		if _, err := manager.Load(ctx, sess.ID()); err != nil {
			t.Fatalf("Load within idle window: %v", err)
		}

		now = now.Add(8 * time.Minute)

		if _, err := manager.Load(ctx, sess.ID()); err != nil {
			t.Fatalf("Load after refresh: %v", err)
		}

		now = now.Add(11 * time.Minute)

		if _, err := manager.Load(ctx, sess.ID()); !errors.Is(err, session.ErrExpired) {
			t.Errorf("Load idle-expired error = %v, want session.ErrExpired", err)
		}
	})
}

func testManagerBounds(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	manager, err := session.New(store, session.Options{MaxBytes: 96, MaxValues: 2})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("a", "1"); err != nil {
		t.Fatalf("Set a: %v", err)
	}

	if err := sess.Set("b", "2"); err != nil {
		t.Fatalf("Set b: %v", err)
	}

	if err := sess.Set("c", "3"); err != nil {
		t.Fatalf("Set c: %v", err)
	}

	if err := manager.Save(ctx, sess); !errors.Is(err, session.ErrTooManyValues) {
		t.Errorf("Save too many values error = %v, want session.ErrTooManyValues", err)
	}

	big, err := session.New(store, session.Options{MaxBytes: 32})
	if err != nil {
		t.Fatalf("session.New small: %v", err)
	}

	bigSess, err := big.Create(ctx)
	if err != nil {
		t.Fatalf("Create small: %v", err)
	}

	if err := bigSess.Set("payload", "0123456789012345678901234567890123456789"); err != nil {
		t.Fatalf("Set payload: %v", err)
	}

	if err := big.Save(ctx, bigSess); !errors.Is(err, session.ErrTooLarge) {
		t.Errorf("Save oversized error = %v, want session.ErrTooLarge", err)
	}

	if _, err := session.New(store, session.Options{Lifetime: -time.Second}); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("negative lifetime error = %v, want session.ErrInvalidConfig", err)
	}
}

func testCookieConfig(t *testing.T) {
	t.Helper()

	cfg := session.DefaultCookieConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("DefaultCookieConfig.Validate: %v", err)
	}

	if !cfg.Secure || !cfg.HTTPOnly || cfg.SameSite != session.SameSiteLax || cfg.Name != session.DefaultCookieName {
		t.Errorf("defaults = %+v, want secure httponly lax hex_session", cfg)
	}

	bad := cfg
	bad.SameSite = session.SameSiteNone
	bad.Secure = false

	if err := bad.Validate(); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("SameSite=None without Secure error = %v, want session.ErrInvalidConfig", err)
	}

	host := cfg
	host.Name = "__Host-hex_session"
	host.Domain = "example.com"

	if err := host.Validate(); !errors.Is(err, session.ErrInvalidConfig) {
		t.Errorf("__Host- with domain error = %v, want session.ErrInvalidConfig", err)
	}
}

func testRecordExpired(t *testing.T) {
	t.Helper()

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	expired := session.Record{ExpiresAt: now, LastSeenAt: now.Add(-time.Minute)}
	if !expired.Expired(now, time.Hour) {
		t.Error("record at absolute expiry boundary = not expired, want expired")
	}

	idle := session.Record{ExpiresAt: now.Add(time.Hour), LastSeenAt: now.Add(-30 * time.Minute)}
	if !idle.Expired(now, 30*time.Minute) {
		t.Error("record at idle boundary = not expired, want expired")
	}

	active := session.Record{ExpiresAt: now.Add(time.Hour), LastSeenAt: now.Add(-time.Minute)}
	if active.Expired(now, 30*time.Minute) {
		t.Error("active record = expired, want active")
	}
}

func testConcurrentStore(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()

	var wg sync.WaitGroup

	for i := 0; i < 4; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			rec := session.Record{
				ID: mustID(t), Data: []byte("x"),
				CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
			}
			if err := store.Create(ctx, rec); err != nil {
				t.Errorf("Create: %v", err)

				return
			}

			if _, err := store.Load(ctx, rec.ID); err != nil {
				t.Errorf("Load: %v", err)
			}

			if err := store.Destroy(ctx, rec.ID); err != nil {
				t.Errorf("Destroy: %v", err)
			}
		}()
	}

	wg.Wait()
}

func mustID(t *testing.T) string {
	t.Helper()

	id, err := session.NewID()
	if err != nil {
		t.Fatalf("session.NewID: %v", err)
	}

	return id
}
