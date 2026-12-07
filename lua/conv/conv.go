// Package conv converts values between Go and Lua.
//
// Lua bindings need the same two answers everywhere: how does a Lua value
// become a Go value, and how does a Go value become a Lua value? conv is
// the single implementation. Bindings call ToGo for inbound arguments and
// ToLua for outbound results, so both directions agree on how scalars,
// tables, slices, maps and nil map onto each other.
//
// ToGo produces untyped Go values (tables become map[string]any or []any).
// When a binding already knows the Go type it wants, Decode binds a Lua
// value into a struct, map, slice or pointer with lua tags, strict
// unknown-key checking and path-aware errors; it is how typed options
// tables reach handlers through lua.Call.Decode.
//
// Neither direction can represent a container that contains itself, so a
// self-referential Lua table or Go slice/map is reported as a "cyclic"
// error instead of consuming the stack and memory until the process dies.
//
// Values conv cannot represent are reported as errors rather than silently
// stringified; call sites that want a best-effort rendering (a debug dump,
// a log attribute) choose that fallback themselves.
package conv

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/yuin/gopher-lua"
)

// ToGo converts a Lua value into its Go equivalent.
//
// The mapping is:
//
//	nil, LNil          -> nil
//	LBool              -> bool
//	LNumber            -> int64 when the number has no fractional part,
//	                      float64 otherwise
//	LString            -> string
//	*LTable (array)    -> []any, recursively converted
//	*LTable (mapping)  -> map[string]any with stringified keys,
//	                      recursively converted
//
// A table is treated as an array when every key is an integer in
// 1..maxn; any other table becomes a map. Unsupported Lua values
// (functions, channels, userdata) return an error.
//
// A table that contains itself, directly or through other tables, has no
// Go equivalent: ToGo returns "conv: cyclic table" rather than following
// the cycle. A table reachable twice without forming a cycle (the same
// table stored under two keys) converts normally.
func ToGo(v lua.LValue) (any, error) {
	return toGo(v, make(map[*lua.LTable]struct{}))
}

// toGo is ToGo carrying the tables on the current conversion path. seen
// holds only the tables being converted right now, so shared subtrees
// convert once per reference while true cycles are reported.
func toGo(v lua.LValue, seen map[*lua.LTable]struct{}) (any, error) {
	if v == nil {
		return nil, nil
	}

	// A typed nil pointer (e.g. (*lua.LTable)(nil)) still satisfies
	// LValue; treat it as Lua's nil rather than dereferencing it.
	if rv := reflect.ValueOf(v); isNilable(rv.Kind()) && rv.IsNil() {
		return nil, nil
	}

	switch t := v.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(t), nil
	case lua.LNumber:
		n := float64(t)
		if n == float64(int64(n)) {
			return int64(n), nil
		}

		return n, nil
	case lua.LString:
		return string(t), nil
	case *lua.LTable:
		return tableToGo(t, seen)
	default:
		return nil, fmt.Errorf("conv: unsupported Lua type %s", v.Type())
	}
}

// ToLua converts a Go value into a Lua value created on L.
//
// The mapping mirrors ToGo: nil becomes LNil, lua.LValue passes through,
// integers/floats/bools/strings become their scalar equivalents, and
// slices, arrays and maps become tables (with fmt.Sprint on non-string
// map keys). Unsupported Go types return an error.
//
// A slice or map that contains itself has no Lua equivalent: ToLua returns
// a "conv: cyclic slice"/"conv: cyclic map" error rather than following
// the cycle.
func ToLua(L *lua.LState, v any) (lua.LValue, error) {
	return toLua(L, v, make(map[cycleKey]struct{}))
}

// toLua is ToLua carrying the containers on the current conversion path.
func toLua(L *lua.LState, v any, seen map[cycleKey]struct{}) (lua.LValue, error) {
	if L == nil {
		return nil, errors.New("conv: nil Lua state")
	}

	if v == nil {
		return lua.LNil, nil
	}

	if lv, ok := v.(lua.LValue); ok {
		if rv := reflect.ValueOf(lv); isNilable(rv.Kind()) && rv.IsNil() {
			return lua.LNil, nil
		}

		return lv, nil
	}

	switch x := v.(type) {
	case string:
		return lua.LString(x), nil
	case bool:
		return lua.LBool(x), nil
	case int:
		return lua.LNumber(x), nil
	case int8:
		return lua.LNumber(x), nil
	case int16:
		return lua.LNumber(x), nil
	case int32:
		return lua.LNumber(x), nil
	case int64:
		return lua.LNumber(x), nil
	case uint:
		return lua.LNumber(x), nil
	case uint8:
		return lua.LNumber(x), nil
	case uint16:
		return lua.LNumber(x), nil
	case uint32:
		return lua.LNumber(x), nil
	case uint64:
		return lua.LNumber(x), nil
	case float32:
		return lua.LNumber(x), nil
	case float64:
		return lua.LNumber(x), nil
	}

	return reflectToLua(L, v, seen)
}

// tableToGo recursively converts a Lua table to []any or map[string]any.
func tableToGo(t *lua.LTable, seen map[*lua.LTable]struct{}) (any, error) {
	if err := enterTable(seen, t); err != nil {
		return nil, err
	}

	defer leaveTable(seen, t)

	maxn := t.MaxN()
	isArray := maxn > 0

	t.ForEach(func(k, _ lua.LValue) {
		num, ok := k.(lua.LNumber)
		if !ok {
			isArray = false

			return
		}

		i := int(num)
		if float64(i) != float64(num) || i < 1 || i > maxn {
			isArray = false
		}
	})

	if isArray {
		out := make([]any, 0, maxn)

		for i := 1; i <= maxn; i++ {
			v, err := toGo(t.RawGetInt(i), seen)
			if err != nil {
				return nil, err
			}

			out = append(out, v)
		}

		return out, nil
	}

	out := make(map[string]any, t.Len())

	var convErr error

	t.ForEach(func(k, v lua.LValue) {
		if convErr != nil {
			return
		}

		gv, err := toGo(v, seen)
		if err != nil {
			convErr = err

			return
		}

		out[k.String()] = gv
	})

	if convErr != nil {
		return nil, convErr
	}

	return out, nil
}

// reflectToLua handles named scalar types and slices, arrays and maps of
// arbitrary element types.
func reflectToLua(L *lua.LState, v any, seen map[cycleKey]struct{}) (lua.LValue, error) {
	rv := reflect.ValueOf(v)

	switch rv.Kind() {
	case reflect.String:
		return lua.LString(rv.String()), nil

	case reflect.Bool:
		return lua.LBool(rv.Bool()), nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return lua.LNumber(rv.Int()), nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return lua.LNumber(rv.Uint()), nil

	case reflect.Float32, reflect.Float64:
		return lua.LNumber(rv.Float()), nil

	case reflect.Slice:
		// An array cannot reach itself (its elements are copies), but a
		// slice header in an interface can, so slices are tracked.
		key := cycleKey{typ: rv.Type(), ptr: rv.Pointer(), len: rv.Len()}
		if err := enterValue(seen, "slice", key); err != nil {
			return nil, err
		}

		defer leaveValue(seen, key)

		return arrayToLua(L, rv, seen)

	case reflect.Array:
		return arrayToLua(L, rv, seen)

	case reflect.Map:
		key := cycleKey{typ: rv.Type(), ptr: rv.Pointer()}
		if err := enterValue(seen, "map", key); err != nil {
			return nil, err
		}

		defer leaveValue(seen, key)

		return mapToLua(L, rv, seen)

	default:
		return nil, fmt.Errorf("conv: unsupported Go type %T", v)
	}
}

// arrayToLua converts a slice or array into a Lua array table.
func arrayToLua(L *lua.LState, rv reflect.Value, seen map[cycleKey]struct{}) (lua.LValue, error) {
	t := L.NewTable()

	for i := 0; i < rv.Len(); i++ {
		item, err := toLua(L, rv.Index(i).Interface(), seen)
		if err != nil {
			return nil, err
		}

		t.RawSetInt(i+1, item)
	}

	return t, nil
}

// mapToLua converts a map into a Lua table with string keys.
func mapToLua(L *lua.LState, rv reflect.Value, seen map[cycleKey]struct{}) (lua.LValue, error) {
	t := L.NewTable()

	for _, key := range rv.MapKeys() {
		item, err := toLua(L, rv.MapIndex(key).Interface(), seen)
		if err != nil {
			return nil, err
		}

		t.RawSetString(mapKey(key), item)
	}

	return t, nil
}

// cycleKey identifies a Go container on a ToLua conversion path. The data
// pointer plus the length is enough to recognise a slice or map that is
// already being converted; typ keeps differently typed containers with the
// same pointer apart.
type cycleKey struct {
	typ reflect.Type
	ptr uintptr
	len int
}

// enterTable records t as being converted. Meeting a table twice on one
// conversion path is a cycle: it has no Go equivalent, and following it
// would recurse until memory or the stack runs out.
func enterTable(seen map[*lua.LTable]struct{}, t *lua.LTable) error {
	if _, ok := seen[t]; ok {
		return errors.New("conv: cyclic table")
	}

	seen[t] = struct{}{}

	return nil
}

// leaveTable drops t from the conversion path once its conversion is done.
func leaveTable(seen map[*lua.LTable]struct{}, t *lua.LTable) {
	delete(seen, t)
}

// enterValue records a Go container of the given kind as being converted,
// reporting a cycle when it is already on the path.
func enterValue(seen map[cycleKey]struct{}, kind string, key cycleKey) error {
	if _, ok := seen[key]; ok {
		return fmt.Errorf("conv: cyclic %s", kind)
	}

	seen[key] = struct{}{}

	return nil
}

// leaveValue drops a Go container from the conversion path.
func leaveValue(seen map[cycleKey]struct{}, key cycleKey) {
	delete(seen, key)
}

// isNilable reports whether a reflect.Kind can hold a nil value.
func isNilable(kind reflect.Kind) bool {
	switch kind {
	case reflect.Pointer, reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Slice:
		return true
	default:
		return false
	}
}

// mapKey renders a Go map key as a Lua table string key.
func mapKey(key reflect.Value) string {
	if key.Kind() == reflect.String {
		return key.String()
	}

	return fmt.Sprint(key.Interface())
}
