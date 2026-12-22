// Package cachetest is the shared contract suite for hex/cache drivers.
//
// External cache drivers validate themselves by calling Run from a test in
// their own package:
//
//	package redis_test
//
//	import (
//		"testing"
//
//		"github.com/jordanbrauer/hex/cache/cachetest"
//		"github.com/jordanbrauer/hex/cache/redis"
//	)
//
//	func TestContract(t *testing.T) {
//		cachetest.Run(t, func(t *testing.T) cache.Cache {
//			c := redis.New(...)
//			t.Cleanup(c.Close)
//			return c
//		})
//	}
//
// The factory must return a fresh, empty cache per call and register any
// cleanup on the provided t. The suite exercises only the exported
// hex/cache.Cache interface.
package cachetest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/cache"
)

// Factory returns a fresh, empty cache driver for one subtest. It may register
// cleanup with t.
type Factory func(t *testing.T) cache.Cache

// Run executes the cache driver contract against caches created by newCache.
func Run(t *testing.T, newCache Factory) {
	t.Helper()

	t.Run("set get and has round trip", func(t *testing.T) {
		testRoundTrip(t, newCache(t))
	})
	t.Run("misses are not errors", func(t *testing.T) {
		testMisses(t, newCache(t))
	})
	t.Run("delete is idempotent", func(t *testing.T) {
		testDelete(t, newCache(t))
	})
	t.Run("clear removes entries when supported", func(t *testing.T) {
		testClear(t, newCache(t))
	})
	t.Run("ttl semantics", func(t *testing.T) {
		testTTL(t, newCache(t))
	})
	t.Run("increment arithmetic and errors", func(t *testing.T) {
		testIncrement(t, newCache(t))
	})
	t.Run("concurrent use is safe", func(t *testing.T) {
		testConcurrent(t, newCache(t))
	})
}

func testRoundTrip(t *testing.T, c cache.Cache) {
	t.Helper()
	ctx := context.Background()

	key := "greeting"
	value := []byte("hello")

	if err := c.Set(ctx, key, value, 0); err != nil {
		t.Fatalf("Set: %v", err)
	}

	got, hit, err := c.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if !hit {
		t.Fatal("Get hit = false, want true")
	}

	if string(got) != string(value) {
		t.Errorf("Get value = %q, want %q", got, value)
	}

	ok, err := c.Has(ctx, key)
	if err != nil {
		t.Fatalf("Has: %v", err)
	}

	if !ok {
		t.Error("Has = false, want true")
	}

	replacement := []byte("goodbye")
	if err := c.Set(ctx, key, replacement, 0); err != nil {
		t.Fatalf("Set overwrite: %v", err)
	}

	got, hit, err = c.Get(ctx, key)
	if err != nil || !hit {
		t.Fatalf("Get after overwrite = (%q, %v, %v), want hit", got, hit, err)
	}

	if string(got) != string(replacement) {
		t.Errorf("Get after overwrite = %q, want %q", got, replacement)
	}
}

func testMisses(t *testing.T, c cache.Cache) {
	t.Helper()
	ctx := context.Background()

	value, hit, err := c.Get(ctx, "absent")
	if err != nil {
		t.Fatalf("Get absent error: %v", err)
	}

	if hit || value != nil {
		t.Errorf("Get absent = (%q, %v), want (nil, false)", value, hit)
	}

	ok, err := c.Has(ctx, "absent")
	if err != nil {
		t.Fatalf("Has absent error: %v", err)
	}

	if ok {
		t.Error("Has absent = true, want false")
	}
}

func testDelete(t *testing.T, c cache.Cache) {
	t.Helper()
	ctx := context.Background()

	if err := c.Delete(ctx, "never-existed"); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}

	if err := c.Set(ctx, "gone", []byte("x"), 0); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := c.Delete(ctx, "gone"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	ok, err := c.Has(ctx, "gone")
	if err != nil {
		t.Fatalf("Has after delete: %v", err)
	}

	if ok {
		t.Error("Has after delete = true, want false")
	}
}

func testClear(t *testing.T, c cache.Cache) {
	t.Helper()
	ctx := context.Background()

	if err := c.Set(ctx, "a", []byte("1"), 0); err != nil {
		t.Fatalf("Set: %v", err)
	}

	// Drivers that treat Clear as destructive may refuse it. When they accept
	// it, every entry must be gone.
	if err := c.Clear(ctx); err != nil {
		t.Logf("Clear refused by driver: %v", err)

		return
	}

	ok, err := c.Has(ctx, "a")
	if err != nil {
		t.Fatalf("Has after clear: %v", err)
	}

	if ok {
		t.Error("Has after clear = true, want false")
	}
}

func testTTL(t *testing.T, c cache.Cache) {
	t.Helper()
	ctx := context.Background()

	if err := c.Set(ctx, "negative", []byte("x"), -time.Second); !errors.Is(err, cache.ErrNegativeTTL) {
		t.Fatalf("Set negative TTL error = %v, want cache.ErrNegativeTTL", err)
	}

	if err := c.Set(ctx, "persistent", []byte("x"), 0); err != nil {
		t.Fatalf("Set persistent: %v", err)
	}

	if err := c.Set(ctx, "ephemeral", []byte("x"), 25*time.Millisecond); err != nil {
		t.Fatalf("Set ttl: %v", err)
	}

	time.Sleep(60 * time.Millisecond)

	if ok, err := c.Has(ctx, "persistent"); err != nil || !ok {
		t.Errorf("Has persistent = (%v, %v), want (true, nil)", ok, err)
	}

	if ok, err := c.Has(ctx, "ephemeral"); err != nil || ok {
		t.Errorf("Has expired = (%v, %v), want (false, nil)", ok, err)
	}

	value, hit, err := c.Get(ctx, "ephemeral")
	if err != nil || hit || value != nil {
		t.Errorf("Get expired = (%q, %v, %v), want (nil, false, nil)", value, hit, err)
	}
}

func testIncrement(t *testing.T, c cache.Cache) {
	t.Helper()
	ctx := context.Background()

	got, err := c.Increment(ctx, "counter", 5)
	if err != nil {
		t.Fatalf("Increment missing: %v", err)
	}

	if got != 5 {
		t.Errorf("Increment missing = %d, want 5", got)
	}

	got, err = c.Increment(ctx, "counter", -2)
	if err != nil {
		t.Fatalf("Increment negative delta: %v", err)
	}

	if got != 3 {
		t.Errorf("Increment negative delta = %d, want 3", got)
	}

	raw, hit, err := c.Get(ctx, "counter")
	if err != nil || !hit {
		t.Fatalf("Get counter = (%q, %v, %v), want hit", raw, hit, err)
	}

	if string(raw) != "3" {
		t.Errorf("counter value = %q, want 3", raw)
	}

	if err := c.Set(ctx, "word", []byte("not-a-number"), 0); err != nil {
		t.Fatalf("Set non-numeric: %v", err)
	}

	if _, err := c.Increment(ctx, "word", 1); err == nil {
		t.Error("Increment non-numeric value error = nil, want error")
	}

	if err := c.Set(ctx, "expiring", []byte("40"), 25*time.Millisecond); err != nil {
		t.Fatalf("Set expiring counter: %v", err)
	}

	time.Sleep(60 * time.Millisecond)

	got, err = c.Increment(ctx, "expiring", 2)
	if err != nil {
		t.Fatalf("Increment expired: %v", err)
	}

	if got != 2 {
		t.Errorf("Increment expired = %d, want 2 (fresh from zero)", got)
	}

	time.Sleep(60 * time.Millisecond)

	ok, err := c.Has(ctx, "expiring")
	if err != nil {
		t.Fatalf("Has incremented expired: %v", err)
	}

	if !ok {
		t.Error("Increment-created entry expired; want no expiration")
	}
}

func testConcurrent(t *testing.T, c cache.Cache) {
	t.Helper()
	ctx := context.Background()

	var wg sync.WaitGroup

	for i := 0; i < 8; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			key := "shared"
			if err := c.Set(ctx, key, []byte("v"), time.Minute); err != nil {
				t.Errorf("Set: %v", err)
			}

			if _, _, err := c.Get(ctx, key); err != nil {
				t.Errorf("Get: %v", err)
			}

			if _, err := c.Increment(ctx, "shared-counter", 1); err != nil {
				t.Errorf("Increment: %v", err)
			}
		}()
	}

	wg.Wait()

	got, err := c.Increment(ctx, "shared-counter", 0)
	if err != nil {
		t.Fatalf("Increment final: %v", err)
	}

	if got != 8 {
		t.Errorf("counter = %d, want 8", got)
	}
}
