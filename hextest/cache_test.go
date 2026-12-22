package hextest_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/hextest"
)

func TestNewRecordingCache_recordsOperationsInOrder(t *testing.T) {
	rc := hextest.NewRecordingCache(t, nil)
	exerciseCacheOperations(t, rc)

	ops := rc.Operations()
	wantOps := []hextest.CacheOp{
		hextest.CacheSet,
		hextest.CacheGet,
		hextest.CacheGet,
		hextest.CacheHas,
		hextest.CacheIncrement,
		hextest.CacheIncrement,
		hextest.CacheDelete,
		hextest.CacheClear,
	}
	if len(ops) != len(wantOps) {
		t.Fatalf("operations = %d, want %d", len(ops), len(wantOps))
	}

	for i, want := range wantOps {
		if ops[i].Op != want {
			t.Errorf("op %d = %q, want %q", i, ops[i].Op, want)
		}

		if ops[i].Err != nil {
			t.Errorf("op %d %s error = %v, want nil", i, ops[i].Op, ops[i].Err)
		}
	}

	if got := rc.OperationsFor("user:1"); len(got) != 4 {
		t.Errorf("operations for user:1 = %d, want 4", len(got))
	}
}

func TestNewRecordingCache_recordsOperationDetails(t *testing.T) {
	rc := hextest.NewRecordingCache(t, nil)
	ctx := t.Context()

	value := []byte("v1")
	if err := rc.Set(ctx, "user:1", value, time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}

	value[0] = 'X'

	got, hit, err := rc.Get(ctx, "user:1")
	if err != nil || !hit || string(got) != "v1" {
		t.Fatalf("Get = %q, hit %t, err %v; want v1/true/nil", got, hit, err)
	}

	if _, hit, err := rc.Get(ctx, "missing"); err != nil || hit {
		t.Fatalf("Get missing = hit %t, err %v; want false/nil", hit, err)
	}

	if present, err := rc.Has(ctx, "user:1"); err != nil || !present {
		t.Fatalf("Has = %t, err %v; want true/nil", present, err)
	}

	if n, err := rc.Increment(ctx, "lookups", 1); err != nil || n != 1 {
		t.Fatalf("Increment = %d, %v; want 1/nil", n, err)
	}

	if n, err := rc.Increment(ctx, "lookups", 2); err != nil || n != 3 {
		t.Fatalf("second Increment = %d, %v; want 3/nil", n, err)
	}

	ops := rc.Operations()
	checks := []struct {
		name string
		ok   bool
	}{
		{"set copies value and ttl", string(ops[0].Value) == "v1" && ops[0].TTL == time.Minute},
		{"get hit copies value", string(ops[1].Value) == "v1" && ops[1].Hit},
		{"get miss hit false", !ops[2].Hit},
		{"has hit true", ops[3].Hit},
		{"first increment fields", ops[4].Delta == 1 && ops[4].Result == 1},
		{"second increment fields", ops[5].Delta == 2 && ops[5].Result == 3},
	}

	for _, check := range checks {
		if !check.ok {
			t.Errorf("%s: %+v", check.name, ops)
		}
	}
}

func exerciseCacheOperations(t *testing.T, rc *hextest.RecordingCache) {
	t.Helper()
	ctx := t.Context()

	value := []byte("v1")
	if err := rc.Set(ctx, "user:1", value, time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if _, hit, err := rc.Get(ctx, "user:1"); err != nil || !hit {
		t.Fatalf("Get hit = hit %t, err %v; want true/nil", hit, err)
	}

	if _, hit, err := rc.Get(ctx, "missing"); err != nil || hit {
		t.Fatalf("Get missing = hit %t, err %v; want false/nil", hit, err)
	}

	if present, err := rc.Has(ctx, "user:1"); err != nil || !present {
		t.Fatalf("Has = %t, err %v; want true/nil", present, err)
	}

	if n, err := rc.Increment(ctx, "lookups", 1); err != nil || n != 1 {
		t.Fatalf("Increment = %d, %v; want 1/nil", n, err)
	}

	if n, err := rc.Increment(ctx, "lookups", 2); err != nil || n != 3 {
		t.Fatalf("second Increment = %d, %v; want 3/nil", n, err)
	}

	if err := rc.Delete(ctx, "user:1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if err := rc.Clear(ctx); err != nil {
		t.Fatalf("Clear: %v", err)
	}
}

func TestRecordingCache_assertionsReadStateWithoutRecording(t *testing.T) {
	rc := hextest.NewRecordingCache(t, nil)
	ctx := t.Context()

	if err := rc.Set(ctx, "state", []byte("ok"), 0); err != nil {
		t.Fatalf("Set state: %v", err)
	}

	if got := rc.AssertPresent("state"); string(got) != "ok" {
		t.Errorf("AssertPresent = %q, want ok", got)
	}

	rc.AssertMissing("missing")
	rc.AssertOperation(hextest.CacheSet, "state")
	rc.AssertOperationCount(hextest.CacheSet, "state", 1)

	ops := rc.Operations()
	if len(ops) != 1 {
		t.Fatalf("assertions added operations: got %d, want 1", len(ops))
	}

	ops[0].Value[0] = 'Y'

	if got := rc.OperationsFor("state")[0].Value; string(got) != "ok" {
		t.Errorf("stored op value changed after caller mutation: %q", got)
	}
}

func TestRecordingCache_recordsErrors(t *testing.T) {
	rc := hextest.NewRecordingCache(t, nil)
	ctx := t.Context()

	err := rc.Set(ctx, "bad", []byte("v"), -time.Second)
	if !errors.Is(err, cache.ErrNegativeTTL) {
		t.Fatalf("Set negative TTL error = %v, want ErrNegativeTTL", err)
	}

	ops := rc.AssertOperation(hextest.CacheSet, "bad")
	if len(ops) != 1 {
		t.Fatalf("Set ops = %d, want 1", len(ops))
	}

	if !errors.Is(ops[0].Err, cache.ErrNegativeTTL) {
		t.Errorf("recorded op error = %v, want ErrNegativeTTL", ops[0].Err)
	}
}

func TestRecordingCache_assertionsReportFailures(t *testing.T) {
	c := &captureTB{TB: t}
	rc := hextest.NewRecordingCache(c, nil)
	ctx := t.Context()

	rc.AssertMissing("missing")
	rc.AssertPresent("missing")
	rc.AssertMissing("missing")

	if err := rc.Set(ctx, "present", []byte("value"), 0); err != nil {
		t.Fatalf("Set: %v", err)
	}

	rc.AssertPresent("present")
	rc.AssertMissing("present")
	rc.AssertOperation(hextest.CacheDelete, "present")
	rc.AssertOperationCount(hextest.CacheSet, "present", 2)

	got := c.errorText()
	for _, want := range []string{
		`cache key "missing" is missing, want present`,
		`cache key "present" is present with value "value", want missing`,
		`delete("present") was not recorded`,
		`set("present") recorded 1 time(s), want 2`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("errors missing %q:\n%s", want, got)
		}
	}

	if got := len(rc.Operations()); got != 1 {
		t.Errorf("assertions added operations: got %d, want 1", got)
	}
}

func TestRecordingCache_isSafeForConcurrentAccess(t *testing.T) {
	rc := hextest.NewRecordingCache(t, nil)
	ctx := t.Context()

	const increments = 50

	var wg sync.WaitGroup

	for range increments {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if _, err := rc.Increment(ctx, "counter", 1); err != nil {
				t.Errorf("Increment: %v", err)
			}
		}()
	}

	wg.Wait()

	ops := rc.Operations()
	if len(ops) != increments {
		t.Fatalf("increment ops = %d, want %d", len(ops), increments)
	}

	for i, op := range ops {
		if op.Result != int64(i+1) {
			t.Errorf("op %d result = %d, want %d", i, op.Result, i+1)
		}
	}
}

func TestRecordingCache_nilReceiverIsSafe(t *testing.T) {
	var rc *hextest.RecordingCache
	ctx := context.Background()

	if _, _, err := rc.Get(ctx, "k"); err == nil {
		t.Error("nil cache Get returned nil error")
	}

	if err := rc.Set(ctx, "k", []byte("v"), 0); err == nil {
		t.Error("nil cache Set returned nil error")
	}

	if err := rc.Delete(ctx, "k"); err == nil {
		t.Error("nil cache Delete returned nil error")
	}

	if _, err := rc.Has(ctx, "k"); err == nil {
		t.Error("nil cache Has returned nil error")
	}

	if err := rc.Clear(ctx); err == nil {
		t.Error("nil cache Clear returned nil error")
	}

	if _, err := rc.Increment(ctx, "k", 1); err == nil {
		t.Error("nil cache Increment returned nil error")
	}

	if got := rc.Operations(); got != nil {
		t.Errorf("nil cache Operations = %#v, want nil", got)
	}

	if got := rc.OperationsFor("k"); got != nil {
		t.Errorf("nil cache OperationsFor = %#v, want nil", got)
	}

	rc.AssertPresent("k")
	rc.AssertMissing("k")
	rc.AssertOperation(hextest.CacheGet, "k")
	rc.AssertOperationCount(hextest.CacheGet, "k", 0)
}
