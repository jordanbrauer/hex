package lua_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/cache"
	cachelua "github.com/jordanbrauer/hex/cache/lua"
	"github.com/jordanbrauer/hex/cache/memory"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// newEnv installs the cache module backed by backend on a fresh Environment.
func newEnv(t *testing.T, backend cache.Cache) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := cachelua.New(cachelua.Bindings{Cache: backend}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	return env
}

// errBackend is the failure every failingCache method reports.
var errBackend = errors.New("backend down")

// failingCache is a cache.Cache whose every operation fails, so the
// module's error path is exercised without a real backend.
type failingCache struct{}

func (failingCache) Get(context.Context, string) ([]byte, bool, error) {
	return nil, false, errBackend
}

func (failingCache) Set(context.Context, string, []byte, time.Duration) error {
	return errBackend
}

func (failingCache) Delete(context.Context, string) error { return errBackend }

func (failingCache) Has(context.Context, string) (bool, error) { return false, errBackend }

func (failingCache) Clear(context.Context) error { return errBackend }

func (failingCache) Increment(context.Context, string, int64) (int64, error) {
	return 0, errBackend
}

func TestNew_zeroBindingsBuildsSchemaWithoutTouchingBackend(t *testing.T) {
	module := cachelua.New(cachelua.Bindings{})

	if module.Name != "cache" {
		t.Fatalf("Name = %q, want cache", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Errorf("module docs not populated: short=%q long=%q", module.Short, module.Long)
	}

	if module.Stub != cachelua.TypeStub {
		t.Errorf("Stub does not match TypeStub")
	}

	want := []string{"get", "set", "delete", "has", "clear", "increment"}

	funcs := module.Functions()
	if len(funcs) != len(want) {
		t.Fatalf("got %d functions, want %d", len(funcs), len(want))
	}

	for i, fn := range funcs {
		if fn.Name != want[i] {
			t.Errorf("function %d = %q, want %q", i, fn.Name, want[i])
		}

		if fn.Doc == "" {
			t.Errorf("%s has no doc", fn.Name)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns %v, want (value, err)", fn.Name, fn.Returns)
		}
	}

	get := funcs[0]
	if len(get.Params) != 1 || get.Params[0].Name != "key" || get.Params[0].Optional {
		t.Errorf("get params = %+v", get.Params)
	}

	set := funcs[1]
	if len(set.Params) != 3 {
		t.Fatalf("set params = %+v", set.Params)
	}

	if !set.Params[2].Optional || set.Params[2].Name != "ttl_seconds" {
		t.Errorf("set ttl param = %+v, want optional ttl_seconds", set.Params[2])
	}

	// With no backend, installing still works and the handler reports the
	// missing binding instead of panicking on a nil dereference.
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local cache = require("cache")
		local v, err = cache.get("k")
		if v ~= nil then error("expected nil value") end
		if err == nil then error("expected an error") end
		if not string.find(tostring(err), "no backend configured", 1, true) then
			error("unexpected message: " .. tostring(err))
		end
	`, "cache_no_backend.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestInstall_registersTypeStub(t *testing.T) {
	env := newEnv(t, memory.New())

	if got := env.Types()["cache"]; got != cachelua.TypeStub {
		t.Errorf("Types()[\"cache\"] = %q, want the cache stub", got)
	}
}

func TestCache_setGetDelete(t *testing.T) {
	env := newEnv(t, memory.New())

	err := env.ExecString(`
		local cache = require("cache")
		local ok, err = cache.set("k", "hello")
		if err ~= nil then error(err) end
		if not ok then error("set ok=false") end

		local v, err = cache.get("k")
		if err ~= nil then error(err) end
		if v ~= "hello" then error("v=" .. tostring(v)) end

		cache.delete("k")

		local gone, err2 = cache.get("k")
		if err2 ~= nil then error(err2) end
		if gone ~= nil then error("still present after delete: " .. tostring(gone)) end
	`, "cache_setget.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCache_hasAndIncrement(t *testing.T) {
	env := newEnv(t, memory.New())

	err := env.ExecString(`
		local cache = require("cache")
		if cache.has("x") then error("has=true before set") end

		local n, err = cache.increment("counter", 5)
		if err ~= nil then error(err) end
		if n ~= 5 then error("first inc n=" .. tostring(n)) end

		local n2, err2 = cache.increment("counter", 3)
		if err2 ~= nil then error(err2) end
		if n2 ~= 8 then error("second inc n=" .. tostring(n2)) end

		if not cache.has("counter") then error("has=false after inc") end
	`, "cache_meta.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCache_clear(t *testing.T) {
	env := newEnv(t, memory.New())

	err := env.ExecString(`
		local cache = require("cache")
		cache.set("a", "1")
		cache.set("b", "2")
		local ok, err = cache.clear()
		if err ~= nil then error(err) end
		if not ok then error("clear ok=false") end

		local a = cache.get("a")
		local b = cache.get("b")
		if a ~= nil or b ~= nil then error("keys still present after clear") end
	`, "cache_clear.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCache_errorPathReturnsTuple(t *testing.T) {
	env := newEnv(t, failingCache{})

	err := env.ExecString(`
		local cache = require("cache")

		local v, err = cache.get("k")
		if v ~= nil or err == nil then error("get did not fail as a tuple") end

		local s, err2 = cache.set("k", "v")
		if s ~= nil or err2 == nil then error("set did not fail as a tuple") end

		local d, err3 = cache.delete("k")
		if d ~= nil or err3 == nil then error("delete did not fail as a tuple") end

		local h, err4 = cache.has("k")
		if h ~= nil or err4 == nil then error("has did not fail as a tuple") end

		local c, err5 = cache.clear()
		if c ~= nil or err5 == nil then error("clear did not fail as a tuple") end

		local n, err6 = cache.increment("k", 1)
		if n ~= nil or err6 == nil then error("increment did not fail as a tuple") end

		if not string.find(tostring(err), "cache.get: backend down", 1, true) then
			error("unexpected get message: " .. tostring(err))
		end
	`, "cache_errors.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCache_argumentErrorsAreTuples(t *testing.T) {
	env := newEnv(t, memory.New())

	err := env.ExecString(`
		local cache = require("cache")

		local v, err = cache.get()
		if v ~= nil then error("get() value not nil") end
		if not string.find(tostring(err), "argument #1", 1, true) then
			error("unexpected message: " .. tostring(err))
		end

		local v2, err2 = cache.get(true)
		if v2 ~= nil then error("get(true) value not nil") end
		if not string.find(tostring(err2), "expected string", 1, true) then
			error("unexpected message: " .. tostring(err2))
		end

		local i, err3 = cache.increment("k", "not-a-number")
		if i ~= nil then error("increment value not nil") end
		if not string.find(tostring(err3), "expected integer", 1, true) then
			error("unexpected message: " .. tostring(err3))
		end
	`, "cache_args.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

// ttlRecordingCache records the TTLs passed to Set so the Lua-side seconds
// contract is pinned without sleeping.
type ttlRecordingCache struct {
	cache.Cache
	ttls []time.Duration
}

func (c *ttlRecordingCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	c.ttls = append(c.ttls, ttl)

	return c.Cache.Set(ctx, key, value, ttl)
}

func TestCache_setTTLIsSeconds(t *testing.T) {
	backend := &ttlRecordingCache{Cache: memory.New()}
	env := newEnv(t, backend)

	err := env.ExecString(`
		local cache = require("cache")
		cache.set("with-ttl", "v", 60)
		cache.set("no-ttl", "v")
	`, "cache_ttl.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}

	want := []time.Duration{60 * time.Second, 0}
	if len(backend.ttls) != len(want) {
		t.Fatalf("recorded %d TTLs, want %d", len(backend.ttls), len(want))
	}

	for i, ttl := range want {
		if backend.ttls[i] != ttl {
			t.Errorf("Set #%d ttl = %v, want %v", i, backend.ttls[i], ttl)
		}
	}
}

func TestCache_luaCoercionIsPreserved(t *testing.T) {
	env := newEnv(t, memory.New())

	err := env.ExecString(`
		local cache = require("cache")

		-- Numbers are valid Lua strings; the previous bindings relied on
		-- gopher-lua's CheckString coercion and this migration keeps it.
		local ok, err = cache.set(123, 456)
		if err ~= nil then error(err) end
		if not ok then error("set ok=false") end

		local v, err2 = cache.get(123)
		if err2 ~= nil then error(err2) end
		if v ~= "456" then error("v=" .. tostring(v)) end

		local has, err3 = cache.has(123)
		if err3 ~= nil then error(err3) end
		if not has then error("has=false for numeric key") end

		-- Numeric strings are valid Lua numbers (TTL seconds, delta).
		local ok2, err4 = cache.set("k", "v", "60")
		if err4 ~= nil then error(err4) end
		if not ok2 then error("set with string ttl failed") end

		local n, err5 = cache.increment("counter", "5")
		if err5 ~= nil then error(err5) end
		if n ~= 5 then error("n=" .. tostring(n)) end
	`, "cache_coercion.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestCache_incrementTruncatesFractionalDelta(t *testing.T) {
	env := newEnv(t, memory.New())

	err := env.ExecString(`
		local cache = require("cache")

		local n, err = cache.increment("counter", 1.9)
		if err ~= nil then error(err) end
		if n ~= 1 then error("fractional delta n=" .. tostring(n)) end

		local n2, err2 = cache.increment("counter", 2)
		if err2 ~= nil then error(err2) end
		if n2 ~= 3 then error("second inc n=" .. tostring(n2)) end
	`, "cache_truncation.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}
