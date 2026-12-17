// Package lua exposes hex/env to Lua scripts as the "env" module.
//
//	local env = require("env")
//
//	local name, err = env.current()     -- "development" | "test" | "production"
//	print(env.name)                     -- the same value, as a module field
//	if env.is_production() then
//	    -- guard destructive writes, etc.
//	end
//	if env.is_test() then ... end
//	if env.is_development() then ... end
//
// The module is stateless once bound; the current environment is captured
// when New builds the descriptor from Bindings — usually from
// *hex.App.Environment(). Apps that hot-swap their environment mid-run
// (rare) can install the module again.
//
// Every function follows the module-wide (value, err) convention recorded in
// ADR-0026: the result and nil on success, nil and a structured error table on failure.
// `env.name` stays a plain module field so it can be interpolated without a
// call — log.info("running", { env = env.name }) — and it reports the same
// value as env.current().
package lua

import (
	"embed"

	"github.com/jordanbrauer/hex/env"
	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `env` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed env.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings configures the 'env' module. Environment is captured when New
// builds the descriptor — usually from *hex.App.Environment() — meaning
// subsequent reads report the value it had at that moment.
type Bindings struct {
	// Environment is the runtime environment reported by env.name,
	// env.current() and the is_* predicates. Required at call time, not at
	// construction time — New(Bindings{}) builds the descriptor for stub
	// generation without an environment.
	Environment env.Environment
}

// New returns the `env` module descriptor. It never dereferences Bindings or
// runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("env")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `env` Lua module installed by hex/lua/provider."
	m.Stub = TypeStub

	return m.
		Field("name", "string", string(b.Environment)).
		Func("current", b.current,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "current")),
			hexlua.Returns("string", "any"),
		).
		Func("is_development", b.isDevelopment,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "is_development")),
			hexlua.Returns("boolean", "any"),
		).
		Func("is_test", b.isTest,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "is_test")),
			hexlua.Returns("boolean", "any"),
		).
		Func("is_production", b.isProduction,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "is_production")),
			hexlua.Returns("boolean", "any"),
		)
}

// current: env.current() -> (string, err)
func (b Bindings) current(*hexlua.Call) (hexlua.Value, error) {
	return string(b.Environment), nil
}

// isDevelopment: env.is_development() -> (boolean, err)
func (b Bindings) isDevelopment(*hexlua.Call) (hexlua.Value, error) {
	return b.Environment.IsDev(), nil
}

// isTest: env.is_test() -> (boolean, err)
func (b Bindings) isTest(*hexlua.Call) (hexlua.Value, error) {
	return b.Environment.IsTest(), nil
}

// isProduction: env.is_production() -> (boolean, err)
func (b Bindings) isProduction(*hexlua.Call) (hexlua.Value, error) {
	return b.Environment.IsProduction(), nil
}
