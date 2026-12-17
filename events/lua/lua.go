// Package lua exposes hex/events to Lua scripts as the "events" module.
//
//	local events = require("events")
//
//	local ok, err = events.emit("user.created", { id = 1, name = "alice" })
//	local ok, err = events.emit("app.ready")   -- no payload
//
// v1 is emit-only. Subscribing from Lua ("events.on(...)") is a follow-up:
// cross-goroutine callbacks into an LState need careful serialisation (the
// LState is not thread-safe), and the REPL / scripting use cases don't need
// it yet. Go-side subscribers registered via app.On see Lua-emitted events
// immediately.
//
// Every function follows the module-wide (value, err) convention recorded in
// ADR-0026: `true` and nil on success, nil and a structured error table on failure. The
// payload, when supplied, is converted with lua/conv so Go subscribers see
// idiomatic maps and slices.
package lua

import (
	"embed"

	hexlua "github.com/jordanbrauer/hex/lua"
)

// TypeStub is the Teal .d.tl source describing the `events` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed events.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Emitter is the small surface events.Bus (and *hex.App) expose to this
// module. Any type with Emit(event, data ...any) error works.
type Emitter interface {
	Emit(event string, data ...any) error
}

// Bindings configures the 'events' module.
type Bindings struct {
	// Emitter is the target for events.emit(). Required at call time, not
	// at construction time — New(Bindings{}) builds the descriptor for stub
	// generation without an emitter. Typically *hex.App itself, which
	// delegates to its *events.Bus.
	Emitter Emitter
}

// New returns the `events` module descriptor. It never dereferences Bindings
// or runs a handler, so New(Bindings{}) is safe and yields the complete
// module tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("events")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `events` Lua module installed by hex/lua/provider."
	m.Stub = TypeStub

	return m.Func("emit", b.emit,
		hexlua.Doc(hexlua.FuncDoc(docsFS, "emit")),
		hexlua.Params(
			hexlua.Required("name", "string"),
			hexlua.Optional("payload", "any"),
		),
		hexlua.Returns("boolean", "any"),
	)
}

// emit: events.emit(name, payload?) -> (boolean, err)
//
// The payload, when supplied, is passed to Go-side subscribers as the first
// vararg to their Subscriber(data ...any) function. Lua tables are converted
// to map[string]any / []any recursively so subscribers see idiomatic Go data.
func (b Bindings) emit(c *hexlua.Call) (hexlua.Value, error) {
	if b.Emitter == nil {
		return nil, c.Errorf("no emitter configured")
	}

	name, err := c.String(1)
	if err != nil {
		return nil, err
	}

	payload, err := c.Value(2)
	if err != nil {
		return nil, err
	}

	if emitErr := b.Emitter.Emit(name, payload); emitErr != nil {
		return nil, c.Errorf("%v", emitErr)
	}

	return true, nil
}
