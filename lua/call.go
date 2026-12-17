package lua

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jordanbrauer/hex/lua/conv"

	lua "github.com/yuin/gopher-lua"
)

// Call is one invocation of a module function. Handlers receive it and use
// its typed accessors to read arguments. Argument indexes follow Lua's
// convention: the first argument is 1.
//
// Accessors return errors rather than raising Lua errors, so a handler can
// hand them back through the (value, err) tuple and the caller sees
// (nil, errTable). Missing and nil arguments are both treated as absent.
type Call struct {
	// L is the live gopher-lua state. Exported as an escape hatch for
	// handlers that need more than the typed accessors.
	L *lua.LState

	// fn is the module-qualified function name, e.g. "cache.get". It
	// prefixes argument and handler errors.
	fn string
}

// Name returns the module-qualified function name, e.g. "cache.get".
func (c *Call) Name() string { return c.fn }

// NumArgs returns the number of arguments the caller supplied.
func (c *Call) NumArgs() int { return c.L.GetTop() }

// Arg returns argument n as a raw Lua value. Absent arguments are LNil.
func (c *Call) Arg(n int) lua.LValue { return c.L.Get(n) }

// Args returns the arguments from index from to the end of the call, in call
// order. It is how a variadic handler consumes its `...` tail without a
// hand-rolled GetTop/Get loop:
//
//	func (b Bindings) join(c *lua.Call) (lua.Value, error) {
//		prefix, err := c.String(1)
//		if err != nil {
//			return nil, err
//		}
//
//		parts := []string{prefix}
//
//		for _, arg := range c.Args(2) {
//			parts = append(parts, arg.String())
//		}
//
//		return strings.Join(parts, ","), nil
//	}
//
// An index below 1 is treated as 1. A call with fewer than from arguments
// yields an empty slice, so a variadic function that was passed no tail needs
// no length guard; arguments the caller passed explicitly as nil are included
// as LNil, exactly as the caller wrote them.
func (c *Call) Args(from int) []lua.LValue {
	if from < 1 {
		from = 1
	}

	top := c.L.GetTop()
	if top < from {
		return []lua.LValue{}
	}

	out := make([]lua.LValue, 0, top-from+1)

	for i := from; i <= top; i++ {
		out = append(out, c.L.Get(i))
	}

	return out
}

// ArgValues converts the arguments from index from to the end with lua/conv,
// the variadic counterpart of Value: a table arrives as map[string]any or
// []any and scalars as bool, int64, float64 or string. An argument conv cannot
// represent is an error naming its position.
func (c *Call) ArgValues(from int) ([]any, error) {
	if from < 1 {
		from = 1
	}

	args := c.Args(from)
	out := make([]any, len(args))

	for i, arg := range args {
		value, err := conv.ToGo(arg)
		if err != nil {
			return nil, fmt.Errorf("%s: argument #%d: %w", c.fn, from+i, err)
		}

		out[i] = value
	}

	return out, nil
}

// String returns argument n as a Go string. Lua strings and numbers are
// accepted; a number is rendered with Lua's number-to-string rules, the
// same coercion gopher-lua's CheckString applies.
func (c *Call) String(n int) (string, error) {
	v := c.L.Get(n)
	if v == lua.LNil {
		return "", c.missing(n, "string")
	}

	if lua.LVCanConvToString(v) {
		return lua.LVAsString(v), nil
	}

	return "", c.wrongType(n, "string", v)
}

// Int returns argument n as an int64, truncating any fractional part.
// Lua numbers and numeric strings are accepted.
func (c *Call) Int(n int) (int64, error) {
	num, err := c.number(n, "integer")
	if err != nil {
		return 0, err
	}

	return int64(num), nil
}

// Number returns argument n as a float64. Lua numbers and numeric strings
// are accepted.
func (c *Call) Number(n int) (float64, error) {
	num, err := c.number(n, "number")
	if err != nil {
		return 0, err
	}

	return float64(num), nil
}

// Bool returns argument n as a Go bool. The argument must be a Lua
// boolean.
func (c *Call) Bool(n int) (bool, error) {
	v := c.L.Get(n)
	if v == lua.LNil {
		return false, c.missing(n, "boolean")
	}

	b, ok := v.(lua.LBool)
	if !ok {
		return false, c.wrongType(n, "boolean", v)
	}

	return bool(b), nil
}

// Table returns argument n as a Lua table.
func (c *Call) Table(n int) (*lua.LTable, error) {
	v := c.L.Get(n)
	if v == lua.LNil {
		return nil, c.missing(n, "table")
	}

	tbl, ok := v.(*lua.LTable)
	if !ok {
		return nil, c.wrongType(n, "table", v)
	}

	return tbl, nil
}

// Function returns argument n as a Lua function.
func (c *Call) Function(n int) (*lua.LFunction, error) {
	v := c.L.Get(n)
	if v == lua.LNil {
		return nil, c.missing(n, "function")
	}

	fn, ok := v.(*lua.LFunction)
	if !ok {
		return nil, c.wrongType(n, "function", v)
	}

	return fn, nil
}

// Value converts argument n to its natural Go value with lua/conv, so a
// table arrives as map[string]any or []any and scalars as bool, int64,
// float64 or string. Absent arguments convert to nil.
func (c *Call) Value(n int) (any, error) {
	v, err := conv.ToGo(c.L.Get(n))
	if err != nil {
		return nil, fmt.Errorf("%s: argument #%d: %w", c.fn, n, err)
	}

	return v, nil
}

// OptString returns argument n as a string, or def when the argument is
// absent.
func (c *Call) OptString(n int, def string) (string, error) {
	if !c.present(n) {
		return def, nil
	}

	return c.String(n)
}

// OptInt returns argument n as an int64, or def when the argument is
// absent. Fractional parts are truncated.
func (c *Call) OptInt(n int, def int64) (int64, error) {
	if !c.present(n) {
		return def, nil
	}

	return c.Int(n)
}

// OptNumber returns argument n as a float64, or def when the argument is
// absent.
func (c *Call) OptNumber(n int, def float64) (float64, error) {
	if !c.present(n) {
		return def, nil
	}

	return c.Number(n)
}

// OptBool returns argument n as a bool, or def when the argument is
// absent.
func (c *Call) OptBool(n int, def bool) (bool, error) {
	if !c.present(n) {
		return def, nil
	}

	return c.Bool(n)
}

// OptTable returns argument n as a Lua table, or nil when the argument is
// absent.
func (c *Call) OptTable(n int) (*lua.LTable, error) {
	if !c.present(n) {
		return nil, nil
	}

	return c.Table(n)
}

// Decode decodes argument n, which must be a Lua table, into the Go value
// out points to.
//
// It is how a binding accepts a typed options or argument table instead of
// hand-reading *lua.LTable keys:
//
//	type execOptions struct {
//		TimeoutMS int  `lua:"timeout_ms"`
//		ReadOnly  bool `lua:"read_only"`
//	}
//
//	func (b *bindings) exec(c *lua.Call) (lua.Value, error) {
//		var opts execOptions
//		if err := c.Decode(2, &opts); err != nil {
//			return nil, err
//		}
//
//		return b.db.Exec(opts.TimeoutMS, opts.ReadOnly)
//	}
//
// lua/conv's decoder rules apply: lua tags with a case-insensitive
// field-name fallback, "-" to skip a field, pointers as absent, nested
// structs and slices/maps, and integral-only numbers for integer fields.
// Unlike the scalar accessors, Decode never coerces between strings and
// numbers. Unknown keys are an error; pass conv.IgnoreUnknown to DecodeWith
// to skip them. Errors are prefixed with the function name and argument
// position, then carry the field path, e.g. "db.exec: argument #2: conv:
// decode: timeout_ms: want integer, got string".
func (c *Call) Decode(n int, out any) error {
	return c.decode(n, out)
}

// DecodeWith is Decode with decoding options, e.g. conv.IgnoreUnknown().
func (c *Call) DecodeWith(n int, out any, opts ...conv.DecodeOption) error {
	return c.decode(n, out, opts...)
}

// OptDecode decodes argument n into out when the argument is present, and
// leaves out untouched when it is absent.
func (c *Call) OptDecode(n int, out any) error {
	if !c.present(n) {
		return nil
	}

	return c.decode(n, out)
}

// OptDecodeWith is OptDecode with decoding options, e.g.
// conv.IgnoreUnknown().
func (c *Call) OptDecodeWith(n int, out any, opts ...conv.DecodeOption) error {
	if !c.present(n) {
		return nil
	}

	return c.decode(n, out, opts...)
}

// OptFunction returns argument n as a Lua function, or nil when the
// argument is absent.
func (c *Call) OptFunction(n int) (*lua.LFunction, error) {
	if !c.present(n) {
		return nil, nil
	}

	return c.Function(n)
}

// Errorf formats a handler error prefixed with the module-qualified
// function name, e.g. "cache.get: no backend configured".
func (c *Call) Errorf(format string, args ...any) error {
	return fmt.Errorf("%s: %s", c.fn, fmt.Sprintf(format, args...))
}

// present reports whether argument n was supplied. LNil counts as absent.
func (c *Call) present(n int) bool { return c.L.Get(n) != lua.LNil }

// decode requires a table argument and decodes it into out with lua/conv.
func (c *Call) decode(n int, out any, opts ...conv.DecodeOption) error {
	v := c.L.Get(n)
	if v == lua.LNil {
		return c.missing(n, "table")
	}

	if _, ok := v.(*lua.LTable); !ok {
		return c.wrongType(n, "table", v)
	}

	if err := conv.DecodeWith(v, out, opts...); err != nil {
		return fmt.Errorf("%s: argument #%d: %w", c.fn, n, err)
	}

	return nil
}

// number returns argument n as a Lua number. Numbers pass through and
// numeric strings are parsed the way gopher-lua's CheckNumber parses them.
func (c *Call) number(n int, want string) (lua.LNumber, error) {
	v := c.L.Get(n)
	if v == lua.LNil {
		return 0, c.missing(n, want)
	}

	if num, ok := v.(lua.LNumber); ok {
		return num, nil
	}

	if str, ok := v.(lua.LString); ok {
		if num, err := parseNumber(string(str)); err == nil {
			return num, nil
		}
	}

	return 0, c.wrongType(n, want, v)
}

// parseNumber parses a Lua numeric string the way gopher-lua does:
// trimmed, integer forms first (including 0x), then floating point.
func parseNumber(s string) (lua.LNumber, error) {
	s = strings.Trim(s, " \t\n")

	if i, err := strconv.ParseInt(s, 0, 64); err == nil {
		return lua.LNumber(i), nil
	}

	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}

	return lua.LNumber(f), nil
}

// missing is the error for an argument the caller did not supply.
func (c *Call) missing(n int, want string) error {
	return fmt.Errorf("%s: argument #%d: expected %s, got nothing", c.fn, n, want)
}

// wrongType is the error for an argument of the wrong Lua type.
func (c *Call) wrongType(n int, want string, got lua.LValue) error {
	return fmt.Errorf("%s: argument #%d: expected %s, got %s", c.fn, n, want, got.Type())
}
