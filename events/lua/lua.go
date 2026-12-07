// Package lua exposes hex/events to Lua scripts as the "events"
// module.
//
//	local events = require("events")
//
//	events.emit("user.created", { id = 1, name = "alice" })
//	events.emit("app.ready")   -- no payload
//
// v1 is emit-only. Subscribing from Lua ("events.on(...)") is a
// follow-up: cross-goroutine callbacks into an LState need careful
// serialisation (the LState is not thread-safe), and the REPL /
// scripting use cases don't need it yet. Go-side subscribers
// registered via app.On see Lua-emitted events immediately.
package lua

import (
	_ "embed"
	"fmt"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/lua/conv"
)

// TypeStub is the Teal .d.tl source describing the `events` module.
//
//go:embed events.d.tl
var TypeStub string

// Emitter is the small surface events.Bus (and *hex.App) expose to
// this module. Any type with Emit(event, data ...any) error works.
type Emitter interface {
	Emit(event string, data ...any) error
}

// Bindings configures the 'events' module.
type Bindings struct {
	// Emitter is the target for events.emit(). Required. Typically
	// *hex.App itself (which delegates to its *events.Bus).
	Emitter Emitter
}

// Loader is the gopher-lua LGFunction registered against
// env.PreloadModule("events", b.Loader).
func (b *Bindings) Loader(L *glua.LState) int {
	mod := L.SetFuncs(L.NewTable(), map[string]glua.LGFunction{
		"emit": b.luaEmit,
	})
	L.Push(mod)

	return 1
}

// luaEmit: events.emit(name, payload?) -> (true, nil) | (nil, err)
//
// The payload, when supplied, is passed to Go-side subscribers as
// the first vararg to their Subscriber(data ...any) function.
// Lua tables are converted to map[string]any / []any recursively so
// subscribers see idiomatic Go data.
func (b *Bindings) luaEmit(L *glua.LState) int {
	if b.Emitter == nil {
		L.Push(glua.LNil)
		L.Push(glua.LString("events.emit: no emitter configured"))

		return 2
	}

	name := L.CheckString(1)

	var payload any
	if L.GetTop() >= 2 {
		value, convErr := conv.ToGo(L.Get(2))
		if convErr != nil {
			L.Push(glua.LNil)
			L.Push(glua.LString(fmt.Sprintf("events.emit: %v", convErr)))

			return 2
		}

		payload = value
	}

	if err := b.Emitter.Emit(name, payload); err != nil {
		L.Push(glua.LNil)
		L.Push(glua.LString(fmt.Sprintf("events.emit: %v", err)))

		return 2
	}

	L.Push(glua.LBool(true))
	L.Push(glua.LNil)

	return 2
}
