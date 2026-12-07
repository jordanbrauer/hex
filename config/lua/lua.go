// Package lua exposes hex/config to Lua scripts as the "config" module.
//
//	local config = require("config")
//
//	local port, err = config.string("server.address")
//	local n, err    = config.int("db.pool.max_open")
//	local dbg, err  = config.bool("app.debug")
//	local t, err    = config.duration("http.timeout")   -- seconds (number)
//	local xs, err   = config.string_slice("app.mirrors")
//
//	local ok, err = config.set("app.name", "reset from REPL")  -- runtime override
//	local exists = config.has("some.key")
//
//	for _, ns in ipairs(config.namespaces()) do
//	    print(ns)
//	end
//
// The `duration` helper returns the value as seconds (Lua number). Convert to
// milliseconds by multiplying by 1000 if needed.
//
// Every function follows the module-wide (value, err) convention recorded in
// ADR-0026: the result and nil on success, nil and a message on failure.
// Getters fail only when the module has no store configured; a missing key is
// not an error — it yields the zero value, exactly as the Go API does.
// config.set surfaces conversion and CUE-schema validation failures.
package lua

import (
	"embed"

	"github.com/jordanbrauer/hex/config"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `config` module. It is
// generated from the New descriptor by `hex gen-lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed config.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the 'config' module.
type Bindings struct {
	// Store is the config store to read/write. Required at call time, not
	// at construction time — New(Bindings{}) builds the descriptor for
	// stub generation without a store.
	Store *config.Store
}

// New returns the `config` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("config")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `config` Lua module installed by hex/lua/provider."
	m.Stub = TypeStub

	return m.
		Func("string", b.string,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "string")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("string", "string"),
		).
		Func("int", b.int,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "int")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("integer", "string"),
		).
		Func("bool", b.bool,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "bool")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("boolean", "string"),
		).
		Func("float", b.float,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "float")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("number", "string"),
		).
		Func("duration", b.duration,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "duration")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("number", "string"),
		).
		Func("string_slice", b.stringSlice,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "string_slice")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("{string}", "string"),
		).
		Func("set", b.set,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "set")),
			hexlua.Params(
				hexlua.Required("key", "string"),
				hexlua.Required("value", "any"),
			),
			hexlua.Returns("boolean", "string"),
		).
		Func("has", b.has,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "has")),
			hexlua.Params(hexlua.Required("key", "string")),
			hexlua.Returns("boolean", "string"),
		).
		Func("namespaces", b.namespaces,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "namespaces")),
			hexlua.Returns("{string}", "string"),
		)
}

// store returns the configured store, or a script error naming the missing
// binding.
func store(c *hexlua.Call, s *config.Store) (*config.Store, error) {
	if s == nil {
		return nil, c.Errorf("no store configured")
	}

	return s, nil
}

// string: config.string(key) -> (string, err)
func (b Bindings) string(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return s.String(key), nil
}

// int: config.int(key) -> (integer, err)
func (b Bindings) int(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return s.Int(key), nil
}

// bool: config.bool(key) -> (boolean, err)
func (b Bindings) bool(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return s.Bool(key), nil
}

// float: config.float(key) -> (number, err)
func (b Bindings) float(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return s.Float64(key), nil
}

// duration: config.duration(key) -> (number, err)
//
// Returns seconds: converting to milliseconds or nanoseconds is arithmetic the
// script does, which keeps the surface small.
func (b Bindings) duration(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return s.Duration(key).Seconds(), nil
}

// stringSlice: config.string_slice(key) -> ({string}, err)
//
// The Lua name is snake_case; the Go handler keeps its idiomatic name
// (ADR-0026).
func (b Bindings) stringSlice(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return s.StringSlice(key), nil
}

// set: config.set(key, value) -> (boolean, err)
//
// Writes a runtime override; conversion and CUE-schema validation failures
// are returned as the tuple's error.
func (b Bindings) set(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	value, err := c.Value(2)
	if err != nil {
		return nil, err
	}

	if err := s.Set(key, value); err != nil {
		return nil, c.Errorf("%v", err)
	}

	return true, nil
}

// has: config.has(key) -> (boolean, err)
func (b Bindings) has(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	key, err := c.String(1)
	if err != nil {
		return nil, err
	}

	return s.Has(key), nil
}

// namespaces: config.namespaces() -> ({string}, err)
func (b Bindings) namespaces(c *hexlua.Call) (hexlua.Value, error) {
	s, err := store(c, b.Store)
	if err != nil {
		return nil, err
	}

	return s.Namespaces(), nil
}
