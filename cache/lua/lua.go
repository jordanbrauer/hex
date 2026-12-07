// Package lua exposes hex/cache to Lua scripts as the "cache"
// module.
//
//	local cache = require("cache")
//
//	local ok, err = cache.set("greeting", "hi")             -- no TTL
//	local ok, err = cache.set("hot", "value", 60)           -- 60s TTL
//	local v, err = cache.get("greeting")                    -- v is nil on a miss
//	local ok, err = cache.has("greeting")
//	local ok, err = cache.delete("greeting")
//	local ok, err = cache.clear()                           -- driver may refuse
//	local n, err = cache.increment("counter", 1)
//
// Every function follows the module-wide (value, err) convention: the
// result and nil on success, nil and a message on failure. cache.get
// reports a miss as (nil, nil) — distinct from an error.
//
// Values are strings on the Lua side; hex/cache stores raw []byte.
// Structured values should be JSON-encoded before caching.
package lua

import (
	"context"
	"embed"
	"time"

	"github.com/jordanbrauer/hex/cache"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `cache` module. It is
// generated from the New descriptor by `hex gen-lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed cache.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the 'cache' module.
type Bindings struct {
	// Cache is the backend to read/write. Required at call time, not at
	// construction time — New(Bindings{}) builds the descriptor for stub
	// generation without a backend.
	Cache cache.Cache

	// Context, when non-nil, is used for every cache call.
	// Defaults to context.Background().
	Context context.Context
}

// New returns the `cache` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("cache")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `cache` Lua module installed by hex/cache/provider."
	m.Stub = TypeStub

	return m.
		Func("get", b.get,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "get")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("string", "string"),
		).
		Func("set", b.set,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "set")),
			hexlua.Params(
				hexlua.Required("key", "string"),
				hexlua.Required("value", "string"),
				hexlua.Optional("ttl_seconds", "number"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("delete", b.delete,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "delete")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("boolean", "string"),
		).
		Func("has", b.has,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "has")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("boolean", "string"),
		).
		Func("clear", b.clear,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "clear")),
			hexlua.Returns("boolean", "string"),
		).
		Func("increment", b.increment,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "increment")),
			hexlua.Params(
				hexlua.Required("key", "string"),
				hexlua.Required("delta", "integer"),
			),
			hexlua.Returns("integer", "string"),
		)
}

// ctx returns the context to use for a cache call, defaulting to
// context.Background when Bindings.Context is nil.
func (b Bindings) ctx() context.Context {
	if b.Context != nil {
		return b.Context
	}

	return context.Background()
}

// get: cache.get(key) -> (value, err)
func (b Bindings) get(c *hexlua.Call) (hexlua.Value, error) {
	if b.Cache == nil {
		return nil, c.Errorf("no backend configured")
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	value, hit, getErr := b.Cache.Get(b.ctx(), key)
	if getErr != nil {
		return nil, c.Errorf("%v", getErr)
	}

	if !hit {
		return nil, nil
	}

	return string(value), nil
}

// set: cache.set(key, value, ttl_seconds?) -> (boolean, err)
func (b Bindings) set(c *hexlua.Call) (hexlua.Value, error) {
	if b.Cache == nil {
		return nil, c.Errorf("no backend configured")
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	value, err := c.String(2)
	if err != nil {
		return nil, err
	}

	ttlSeconds, err := c.OptNumber(3, 0)
	if err != nil {
		return nil, err
	}

	if setErr := b.Cache.Set(b.ctx(), key, []byte(value), time.Duration(ttlSeconds*float64(time.Second))); setErr != nil {
		return nil, c.Errorf("%v", setErr)
	}

	return true, nil
}

// delete: cache.delete(key) -> (boolean, err)
func (b Bindings) delete(c *hexlua.Call) (hexlua.Value, error) {
	if b.Cache == nil {
		return nil, c.Errorf("no backend configured")
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	if delErr := b.Cache.Delete(b.ctx(), key); delErr != nil {
		return nil, c.Errorf("%v", delErr)
	}

	return true, nil
}

// has: cache.has(key) -> (boolean, err)
func (b Bindings) has(c *hexlua.Call) (hexlua.Value, error) {
	if b.Cache == nil {
		return nil, c.Errorf("no backend configured")
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	ok, hasErr := b.Cache.Has(b.ctx(), key)
	if hasErr != nil {
		return nil, c.Errorf("%v", hasErr)
	}

	return ok, nil
}

// clear: cache.clear() -> (boolean, err)
//
// Driver may refuse (Redis / production) and return an error;
// that's honoured here.
func (b Bindings) clear(c *hexlua.Call) (hexlua.Value, error) {
	if b.Cache == nil {
		return nil, c.Errorf("no backend configured")
	}

	if clearErr := b.Cache.Clear(b.ctx()); clearErr != nil {
		return nil, c.Errorf("%v", clearErr)
	}

	return true, nil
}

// increment: cache.increment(key, delta) -> (integer, err)
func (b Bindings) increment(c *hexlua.Call) (hexlua.Value, error) {
	if b.Cache == nil {
		return nil, c.Errorf("no backend configured")
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	delta, err := c.Int(2)
	if err != nil {
		return nil, err
	}

	n, incErr := b.Cache.Increment(b.ctx(), key, delta)
	if incErr != nil {
		return nil, c.Errorf("%v", incErr)
	}

	return n, nil
}
