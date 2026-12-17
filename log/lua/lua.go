// Package lua exposes hex/log to Lua scripts as the "log" module.
//
//	local log = require("log")
//
//	local ok, err = log.info("hello", { user = "alice" })
//	local ok, err = log.debug("query", { sql = "SELECT ..." })
//	local ok, err = log.warn("slow", { ms = 823 })
//	local ok, err = log.error("boom", { err = tostring(err) })
//
// The optional second argument is a table of key/value attributes, forwarded
// to slog / hex/log as structured fields. Keys should be strings; values are
// converted with lua/conv (numbers, strings, bools, nil, and tables as nested
// maps/slices). Values lua/conv cannot express fall back to their Lua string
// form, because logging is best-effort.
//
// The module delegates to hex/log's package-level functions, which in turn
// use slog.Default. This lets tests swap the global handler via
// slog.SetDefault and see Lua-side log calls captured.
//
// Every function follows the module-wide (value, err) convention recorded in
// ADR-0026: `true` and nil on success, nil and a structured error table on failure. A call
// fails when the message is missing, is not a string, or when the optional
// attributes argument is present but is not a table.
package lua

import (
	"embed"

	glua "github.com/yuin/gopher-lua"

	hexlog "github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
)

// TypeStub is the Teal .d.tl source describing the `log` module. It is
// generated from the New descriptor by `hex gen lua`: edit the descriptor
// below, then run `just lua`, rather than editing the file by hand.
//
//go:embed log.d.tl
var TypeStub string

//go:embed module.md
var moduleMD string

//go:embed docs/*.md
var docsFS embed.FS

// Bindings is intentionally empty — the log module has no state to carry
// (slog.Default is a global). The type exists for symmetry with the other
// Lua bridges and so providers construct every module the same way.
type Bindings struct{}

// New returns the `log` module descriptor. It never dereferences Bindings or
// runs a handler, so New(Bindings{}) is safe and yields the complete module
// tree for schema and stub generation.
func New(b Bindings) *hexlua.Module {
	short, long := hexlua.ParseDoc(moduleMD)

	m := hexlua.NewModule("log")
	m.Short = short
	m.Long = long
	m.StubDoc = "Type stub for the `log` Lua module installed by hex/lua/provider."
	m.Stub = TypeStub

	return m.
		Func("debug", b.debug,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "debug")),
			hexlua.Params(attrsParam...),
			hexlua.Returns("boolean", "any"),
		).
		Func("info", b.info,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "info")),
			hexlua.Params(attrsParam...),
			hexlua.Returns("boolean", "any"),
		).
		Func("warn", b.warn,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "warn")),
			hexlua.Params(attrsParam...),
			hexlua.Returns("boolean", "any"),
		).
		Func("error", b.error,
			hexlua.Doc(hexlua.FuncDoc(docsFS, "error")),
			hexlua.Params(attrsParam...),
			hexlua.Returns("boolean", "any"),
		)
}

// attrsParam is the schema every level shares: a message plus optional
// structured attributes.
var attrsParam = []hexlua.Param{
	hexlua.Required("msg", "string"),
	hexlua.Optional("attrs", "{string:any}"),
}

// debug: log.debug(msg, attrs?) -> (boolean, err)
func (b Bindings) debug(c *hexlua.Call) (hexlua.Value, error) {
	return b.dispatch(c, hexlog.Debug)
}

// info: log.info(msg, attrs?) -> (boolean, err)
func (b Bindings) info(c *hexlua.Call) (hexlua.Value, error) {
	return b.dispatch(c, hexlog.Info)
}

// warn: log.warn(msg, attrs?) -> (boolean, err)
func (b Bindings) warn(c *hexlua.Call) (hexlua.Value, error) {
	return b.dispatch(c, hexlog.Warn)
}

// error: log.error(msg, attrs?) -> (boolean, err)
func (b Bindings) error(c *hexlua.Call) (hexlua.Value, error) {
	return b.dispatch(c, hexlog.Error)
}

// dispatch reads the message + optional attrs table and forwards to the
// given hex/log function. Attrs are flattened into key/value pairs
// (slog-style variadic args).
func (b Bindings) dispatch(c *hexlua.Call, fn func(msg string, args ...any)) (hexlua.Value, error) {
	msg, err := c.String(1)
	if err != nil {
		return nil, err
	}

	args, err := attrs(c, 2)
	if err != nil {
		return nil, err
	}

	fn(msg, args...)

	return true, nil
}

// attrs flattens the optional attributes table at argument n into slog's
// key/value variadic form. An absent argument yields no pairs.
func attrs(c *hexlua.Call, n int) ([]any, error) {
	tbl, err := c.OptTable(n)
	if err != nil {
		return nil, err
	}

	if tbl == nil {
		return nil, nil
	}

	var out []any

	tbl.ForEach(func(k, v glua.LValue) {
		out = append(out, k.String(), attrValue(v))
	})

	return out, nil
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
