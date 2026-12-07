// Package lua exposes hex/log to Lua scripts as the "log" module.
//
//	local log = require("log")
//
//	log.info("hello",  { user = "alice" })
//	log.debug("query", { sql = "SELECT ..." })
//	log.warn("slow",   { ms = 823 })
//	log.error("boom",  { err = tostring(err) })
//
// The optional second argument is a table of key/value attributes,
// forwarded to slog / hex/log as structured fields. Keys should be
// strings; values are converted with lua/conv (numbers, strings, bools,
// nil, and tables as nested maps/slices). Values lua/conv cannot express
// fall back to their Lua string form.
//
// The module delegates to hex/log's package-level functions, which
// in turn use slog.Default. This lets tests swap the global handler
// via slog.SetDefault and see Lua-side log calls captured.
package lua

import (
	_ "embed"

	glua "github.com/yuin/gopher-lua"

	hexlog "github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/lua/conv"
)

// TypeStub is the Teal .d.tl source describing the `log` module.
//
//go:embed log.d.tl
var TypeStub string

// Bindings is intentionally empty — the log module has no state to
// carry (slog.Default is a global). The type exists for symmetry
// with the other Lua bridges and to keep the Loader signature
// method-shaped.
type Bindings struct{}

// Loader is the gopher-lua LGFunction registered against
// env.PreloadModule("log", b.Loader).
func (b *Bindings) Loader(L *glua.LState) int {
	mod := L.SetFuncs(L.NewTable(), map[string]glua.LGFunction{
		"debug": b.luaDebug,
		"info":  b.luaInfo,
		"warn":  b.luaWarn,
		"error": b.luaError,
	})
	L.Push(mod)

	return 1
}

func (b *Bindings) luaDebug(L *glua.LState) int { return b.dispatch(L, hexlog.Debug) }
func (b *Bindings) luaInfo(L *glua.LState) int  { return b.dispatch(L, hexlog.Info) }
func (b *Bindings) luaWarn(L *glua.LState) int  { return b.dispatch(L, hexlog.Warn) }
func (b *Bindings) luaError(L *glua.LState) int { return b.dispatch(L, hexlog.Error) }

// dispatch reads the message + optional attrs table and forwards to
// the given hex/log function. Attrs are flattened into key/value
// pairs (slog-style variadic args).
func (b *Bindings) dispatch(L *glua.LState, fn func(msg string, args ...any)) int {
	msg := L.CheckString(1)

	var args []any

	if L.GetTop() >= 2 {
		if tbl, ok := L.Get(2).(*glua.LTable); ok {
			tbl.ForEach(func(k, v glua.LValue) {
				args = append(args, k.String(), attrValue(v))
			})
		}
	}

	fn(msg, args...)

	return 0
}

// attrValue converts one structured-logging attribute value. Logging is
// best-effort, so values lua/conv cannot represent (functions, channels,
// userdata) fall back to their Lua string form instead of failing the log
// call.
func attrValue(v glua.LValue) any {
	value, err := conv.ToGo(v)
	if err != nil {
		return v.String()
	}

	return value
}
