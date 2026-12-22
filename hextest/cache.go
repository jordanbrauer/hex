package hextest

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/cache"
	"github.com/jordanbrauer/hex/cache/memory"
)

// CacheOp names one Cache interface operation recorded by a RecordingCache.
type CacheOp string

// Cache operations tracked by RecordingCache.
const (
	CacheGet       CacheOp = "get"
	CacheSet       CacheOp = "set"
	CacheDelete    CacheOp = "delete"
	CacheHas       CacheOp = "has"
	CacheClear     CacheOp = "clear"
	CacheIncrement CacheOp = "increment"
)

// CacheOperation is one cache operation captured by a RecordingCache. Value
// holds the value returned by Get or written by Set; Hit holds Get/Has's hit
// flag; Delta and Result hold Increment's argument and return value; Err holds
// the operation's error when it was non-nil.
type CacheOperation struct {
	Op     CacheOp
	Key    string
	Value  []byte
	TTL    time.Duration
	Delta  int64
	Hit    bool
	Result int64
	Err    error
}

// RecordingCache wraps a cache.Cache, delegates every operation to it, and
// records what happened for assertions. A nil base passed to NewRecordingCache
// selects a fresh hex/cache/memory backend.
//
// All Cache methods and read/assertion methods are safe for concurrent use.
// State assertions inspect the wrapped cache directly and do not add an
// operation to the log.
type RecordingCache struct {
	t    testing.TB
	mu   sync.Mutex
	base cache.Cache
	ops  []CacheOperation
}

// NewRecordingCache wraps base in a RecordingCache. Passing a nil base uses a
// fresh hex/cache/memory cache, which is the common case for action and
// service tests; pass a cache with a controlled clock when TTL expiry matters.
func NewRecordingCache(t testing.TB, base cache.Cache) *RecordingCache {
	if t != nil {
		t.Helper()
	}

	if base == nil {
		base = memory.New()
	}

	return &RecordingCache{t: t, base: base}
}

// Get delegates to the wrapped cache and records the value, hit flag, and
// error.
func (r *RecordingCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if r == nil {
		return nil, false, errors.New("hextest: cache: nil RecordingCache")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	value, hit, err := r.base.Get(ctx, key)
	r.ops = append(r.ops, CacheOperation{
		Op:    CacheGet,
		Key:   key,
		Value: bytes.Clone(value),
		Hit:   hit,
		Err:   err,
	})

	return value, hit, err
}

// Set delegates to the wrapped cache and records the value, TTL, and error.
func (r *RecordingCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if r == nil {
		return errors.New("hextest: cache: nil RecordingCache")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	err := r.base.Set(ctx, key, value, ttl)
	r.ops = append(r.ops, CacheOperation{
		Op:    CacheSet,
		Key:   key,
		Value: bytes.Clone(value),
		TTL:   ttl,
		Err:   err,
	})

	return err
}

// Delete delegates to the wrapped cache and records the key and error.
func (r *RecordingCache) Delete(ctx context.Context, key string) error {
	if r == nil {
		return errors.New("hextest: cache: nil RecordingCache")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	err := r.base.Delete(ctx, key)
	r.ops = append(r.ops, CacheOperation{Op: CacheDelete, Key: key, Err: err})

	return err
}

// Has delegates to the wrapped cache and records the key, hit flag, and error.
func (r *RecordingCache) Has(ctx context.Context, key string) (bool, error) {
	if r == nil {
		return false, errors.New("hextest: cache: nil RecordingCache")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	hit, err := r.base.Has(ctx, key)
	r.ops = append(r.ops, CacheOperation{Op: CacheHas, Key: key, Hit: hit, Err: err})

	return hit, err
}

// Clear delegates to the wrapped cache and records the error.
func (r *RecordingCache) Clear(ctx context.Context) error {
	if r == nil {
		return errors.New("hextest: cache: nil RecordingCache")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	err := r.base.Clear(ctx)
	r.ops = append(r.ops, CacheOperation{Op: CacheClear, Err: err})

	return err
}

// Increment delegates to the wrapped cache and records the delta, result, and
// error.
func (r *RecordingCache) Increment(ctx context.Context, key string, delta int64) (int64, error) {
	if r == nil {
		return 0, errors.New("hextest: cache: nil RecordingCache")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	result, err := r.base.Increment(ctx, key, delta)
	r.ops = append(r.ops, CacheOperation{
		Op:     CacheIncrement,
		Key:    key,
		Delta:  delta,
		Result: result,
		Err:    err,
	})

	return result, err
}

// Operations returns a copy of every recorded operation in call order. Value
// slices are copied defensively.
func (r *RecordingCache) Operations() []CacheOperation {
	if r == nil {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	return cloneCacheOperations(r.ops)
}

// OperationsFor returns a copy of the recorded operations for key in call
// order. Value slices are copied defensively.
func (r *RecordingCache) OperationsFor(key string) []CacheOperation {
	if r == nil {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var out []CacheOperation

	for _, op := range r.ops {
		if op.Key == key {
			out = append(out, cloneCacheOperation(op))
		}
	}

	return out
}

// AssertPresent fails the test unless key is present in the wrapped cache, and
// returns a copy of its current bytes. It does not record an operation.
func (r *RecordingCache) AssertPresent(key string) []byte {
	if r != nil && r.t != nil {
		r.t.Helper()
	}

	if r == nil {
		r.failf("AssertPresent(%q): RecordingCache is nil", key)

		return nil
	}

	value, hit, err := r.base.Get(context.Background(), key)
	if err != nil {
		r.failf("cache key %q lookup failed: %v", key, err)

		return nil
	}

	if !hit {
		r.failf("cache key %q is missing, want present", key)

		return nil
	}

	return bytes.Clone(value)
}

// AssertMissing fails the test when key is present in the wrapped cache. It
// does not record an operation.
func (r *RecordingCache) AssertMissing(key string) {
	if r != nil && r.t != nil {
		r.t.Helper()
	}

	if r == nil {
		r.failf("AssertMissing(%q): RecordingCache is nil", key)

		return
	}

	value, hit, err := r.base.Get(context.Background(), key)
	if err != nil {
		r.failf("cache key %q lookup failed: %v", key, err)

		return
	}

	if hit {
		r.failf("cache key %q is present with value %q, want missing", key, value)
	}
}

// AssertOperation fails the test unless at least one operation of op kind on
// key was recorded, and returns the matching operations in call order.
func (r *RecordingCache) AssertOperation(op CacheOp, key string) []CacheOperation {
	if r != nil && r.t != nil {
		r.t.Helper()
	}

	matches := r.operationsMatching(op, key)
	if len(matches) == 0 {
		r.failf("%s(%q) was not recorded; operations: %s", op, key, r.describeOps())
	}

	return matches
}

// AssertOperationCount fails the test unless op kind on key was recorded
// exactly want times, and returns the matching operations in call order.
func (r *RecordingCache) AssertOperationCount(op CacheOp, key string, want int) []CacheOperation {
	if r != nil && r.t != nil {
		r.t.Helper()
	}

	matches := r.operationsMatching(op, key)
	if len(matches) != want {
		r.failf("%s(%q) recorded %d time(s), want %d", op, key, len(matches), want)
	}

	return matches
}

func (r *RecordingCache) operationsMatching(op CacheOp, key string) []CacheOperation {
	if r == nil {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	var out []CacheOperation

	for _, candidate := range r.ops {
		if candidate.Op == op && candidate.Key == key {
			out = append(out, cloneCacheOperation(candidate))
		}
	}

	return out
}

func (r *RecordingCache) describeOps() string {
	if r == nil {
		return "none"
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.ops) == 0 {
		return "none"
	}

	parts := make([]string, len(r.ops))
	for i, op := range r.ops {
		parts[i] = string(op.Op) + "(" + op.Key + ")"
	}

	return strings.Join(parts, ", ")
}

func (r *RecordingCache) failf(format string, args ...any) {
	if r == nil || r.t == nil {
		return
	}

	r.t.Helper()
	r.t.Errorf("hextest: cache: "+format, args...)
}

func cloneCacheOperations(ops []CacheOperation) []CacheOperation {
	if len(ops) == 0 {
		return nil
	}

	cloned := make([]CacheOperation, len(ops))
	for i, op := range ops {
		cloned[i] = cloneCacheOperation(op)
	}

	return cloned
}

func cloneCacheOperation(op CacheOperation) CacheOperation {
	op.Value = bytes.Clone(op.Value)

	return op
}

// Compile-time proof of interface conformance.
var _ cache.Cache = (*RecordingCache)(nil)
