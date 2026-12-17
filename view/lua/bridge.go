package lua

import (
	"errors"
	"fmt"
	"html/template"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
)

// safeHTML is the private Go value stored in Lua userdata produced by
// SafeHTML. Lua userdata cannot be fabricated from ordinary template
// arguments or tables, so trusted HTML requires an explicit SafeHTML call;
// ordinary strings and tables stay escaped by html/template.
type safeHTML struct {
	text string
}

// installSafeHTML registers the script-facing SafeHTML(value) helper on L.
// Scripts return its userdata result to emit trusted HTML; any ordinary Lua
// string remains untrusted and is escaped by html/template. SafeHTML is an
// internal runtime global, never exported as a template func or data field.
func installSafeHTML(L *glua.LState) {
	L.SetGlobal("SafeHTML", L.NewFunction(func(L *glua.LState) int {
		ud := L.NewUserData()
		ud.Value = safeHTML{text: L.CheckString(1)}
		L.Push(ud)

		return 1
	}))
}

// wrapTemplateFunc turns one Lua function global into a Go template func.
//
// Arguments convert from Go with conv.ToLua and results convert back with
// hex/lua/conv, with SafeHTML userdata restored to template.HTML. A function
// may return a single value, an arbitrary table (which becomes map[string]any
// or []any), multiple values ([]any), or the documented (value, err) pair: a
// second result of Lua nil means success, while any non-nil second result is
// an error message propagated from template execution. Other strings stay
// strings and are escaped normally by html/template.
//
// Every runtime, conversion, and returned error names both the Lua function
// and its defining script path. Calls borrow a pooled Lua state for the
// owning directory scope, so concurrent renders never share a live LState
// and script chunks are not compiled or run on each render.
func wrapTemplateFunc(scope *scopeEnv, source, name string) func(...any) (any, error) {
	label := source + ": " + name

	return func(args ...any) (any, error) {
		return scope.callTemplate(name, label, args)
	}
}

// callTemplate invokes one exported Lua function for a template call through a
// protected call plus a last-resort recover and applies the (value, err)
// template return convention.
func (s *scopeEnv) callTemplate(name, label string, args []any) (result any, err error) {
	err = hexlua.Protect(label, func() error {
		env, borrowErr := s.pool.borrow()
		if borrowErr != nil {
			return fmt.Errorf("view/lua: %s: %w", label, borrowErr)
		}

		defer s.pool.release(env)

		values, callErr := callRawValues(env, name, label, args, conv.ToLua)
		if callErr != nil {
			return fmt.Errorf("view/lua: %s: %w", label, callErr)
		}

		converted, convErr := templateResult(values, label)
		if convErr != nil {
			return convErr
		}

		result = converted

		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

// templateResult applies the template boundary return convention: one result
// is the value, two results are (value, err) with Lua nil meaning success, and
// more than two results stay a []any of values. The error slot accepts both a
// raw string and a structured Lua error table through the canonical conversion
// seam; returned errors are wrapped with the script and function label.
func templateResult(values []glua.LValue, label string) (any, error) {
	switch len(values) {
	case 0:
		return nil, nil
	case 1:
		value, err := luaResultValue(values[0], 1)
		if err != nil {
			return nil, fmt.Errorf("view/lua: %s: %w", label, err)
		}

		return value, nil
	case 2:
		value, err := luaResultValue(values[0], 1)
		if err != nil {
			return nil, fmt.Errorf("view/lua: %s: %w", label, err)
		}

		if values[1] == nil || values[1] == glua.LNil {
			return value, nil
		}

		if reported := hexlua.ErrorFromLua(values[1]); reported != nil {
			return nil, fmt.Errorf("view/lua: %s: %w", label, reported)
		}

		return value, nil
	default:
		out := make([]any, len(values))

		for i, value := range values {
			converted, err := luaResultValue(value, i+1)
			if err != nil {
				return nil, fmt.Errorf("view/lua: %s: %w", label, err)
			}

			out[i] = converted
		}

		return out, nil
	}
}

// luaResultValue converts one returned Lua value with the SafeHTML-aware Go
// converter, naming its position on failure.
func luaResultValue(value glua.LValue, index int) (any, error) {
	converted, err := luaToGo(value)
	if err != nil {
		return nil, fmt.Errorf("result #%d: %w", index, err)
	}

	return converted, nil
}

type argConverter func(*glua.LState, any) (glua.LValue, error)

// invokeRaw borrows one state from the owning scope's pool, calls the global
// function name with arguments converted by toLua, and returns every Lua
// result converted to Go without applying the template (value, err)
// convention. Inherited wrappers use it so a script sees the callee's raw
// multiple results.
func (s *scopeEnv) invokeRaw(name, label string, args []any, toLua argConverter) (results []any, err error) {
	err = hexlua.Protect(label, func() error {
		env, borrowErr := s.pool.borrow()
		if borrowErr != nil {
			return fmt.Errorf("view/lua: %s: %w", label, borrowErr)
		}

		defer s.pool.release(env)

		values, callErr := callRawValues(env, name, label, args, toLua)
		if callErr != nil {
			return fmt.Errorf("view/lua: %s: %w", label, callErr)
		}

		converted := make([]any, len(values))

		for i, value := range values {
			out, convErr := luaToGo(value)
			if convErr != nil {
				return fmt.Errorf("view/lua: %s: result #%d: %w", label, i+1, convErr)
			}

			converted[i] = out
		}

		results = converted

		return nil
	})
	if err != nil {
		return nil, err
	}

	return results, nil
}

// callRawValues is the single Lua invocation seam. It resolves the named
// global function, converts arguments with toLua, invokes the function under
// the protected + last-resort boundary, and returns every raw Lua result. The
// caller is responsible for restoring the stack (the deferred SetTop below
// runs after the result slice is copied).
func callRawValues(env *hexlua.Environment, name, label string, args []any, toLua argConverter) (results []glua.LValue, err error) {
	if env == nil || env.L == nil {
		return nil, fmt.Errorf("lua environment is closed")
	}

	L := env.L
	base := L.GetTop()
	defer L.SetTop(base)

	fn, ok := L.GetGlobal(name).(*glua.LFunction)
	if !ok {
		return nil, fmt.Errorf("%s is not a Lua function", name)
	}

	luaArgs := make([]glua.LValue, len(args))

	for i, arg := range args {
		lv, convErr := toLua(L, arg)
		if convErr != nil {
			return nil, fmt.Errorf("argument #%d: %w", i+1, convErr)
		}

		luaArgs[i] = lv
	}

	err = hexlua.Protect(label, func() error {
		return hexlua.CallProtected(L, fn, glua.MultRet, label, luaArgs...)
	})
	if err != nil {
		return nil, err
	}

	nret := L.GetTop() - base
	out := make([]glua.LValue, nret)

	for i := range nret {
		out[i] = L.Get(base + 1 + i)
	}

	return out, nil
}

// installInheritedGlobal exposes one parent-scope binding in a child scope's
// Lua environment. Inherited functions call the owning parent scope's pool
// through Go conversion, so a parent function keeps resolving its own scope's
// globals instead of the child's shadows.
func installInheritedGlobal(env *hexlua.Environment, name string, b binding) error {
	switch b.kind {
	case bindingFunc:
		label := b.source + ": " + name
		env.L.SetGlobal(name, env.L.NewFunction(func(L *glua.LState) int {
			return callInheritedGlobal(L, name, label, b.owner)
		}))

		return nil
	case bindingData:
		lv, err := toLuaPreservingHTML(env.L, b.value)
		if err != nil {
			return err
		}

		env.L.SetGlobal(name, lv)

		return nil
	default:
		return fmt.Errorf("unknown binding kind %d", b.kind)
	}
}

// callInheritedGlobal invokes one parent-scope binding for a child scope. It
// recovers any panic inside the Go bridge and raises it as a Lua error so the
// outer protected call reports it canonically with a traceback.
func callInheritedGlobal(L *glua.LState, name, label string, owner *scopeEnv) (pushed int) {
	err := hexlua.Protect(label, func() error {
		nargs := L.GetTop()
		args := make([]any, 0, nargs)

		for i := 1; i <= nargs; i++ {
			value, convErr := luaToGo(L.Get(i))
			if convErr != nil {
				return fmt.Errorf("%s: argument #%d: %w", label, i, convErr)
			}

			args = append(args, value)
		}

		results, callErr := owner.invokeRaw(name, label, args, toLuaPreservingHTML)
		if callErr != nil {
			return callErr
		}

		converted := make([]glua.LValue, 0, len(results))

		for _, result := range results {
			lv, convErr := toLuaPreservingHTML(L, result)
			if convErr != nil {
				return fmt.Errorf("%s: result: %w", label, convErr)
			}

			converted = append(converted, lv)
		}

		for _, value := range converted {
			L.Push(value)
		}

		pushed = len(converted)

		return nil
	})
	if err != nil {
		L.RaiseError("%s", hexlua.Report(err))

		return 0
	}

	return pushed
}

// toLuaPreservingHTML converts a Go value to Lua while keeping template.HTML
// values as SafeHTML userdata across state boundaries. Other values defer to
// conv.ToLua.
func toLuaPreservingHTML(L *glua.LState, v any) (glua.LValue, error) {
	switch x := v.(type) {
	case template.HTML:
		ud := L.NewUserData()
		ud.Value = safeHTML{text: string(x)}

		return ud, nil
	case map[string]any:
		tbl := L.NewTable()

		for key, item := range x {
			lv, err := toLuaPreservingHTML(L, item)
			if err != nil {
				return nil, err
			}

			tbl.RawSetString(key, lv)
		}

		return tbl, nil
	case []any:
		tbl := L.NewTable()

		for i, item := range x {
			lv, err := toLuaPreservingHTML(L, item)
			if err != nil {
				return nil, err
			}

			tbl.RawSetInt(i+1, lv)
		}

		return tbl, nil
	default:
		return conv.ToLua(L, v)
	}
}

// toGoValue converts a Lua value through hex/lua/conv and restores SafeHTML
// userdata, recursively, as template.HTML. Ordinary strings and tables pass
// through unchanged so html/template keeps escaping them.
func toGoValue(v glua.LValue) (any, error) {
	return luaToGo(v)
}

// luaToGo converts a Lua value to Go using conv for scalars while recognizing
// SafeHTML userdata anywhere in a returned table.
func luaToGo(v glua.LValue) (any, error) {
	return luaToGoSeen(v, map[*glua.LTable]struct{}{})
}

func luaToGoSeen(v glua.LValue, seen map[*glua.LTable]struct{}) (any, error) {
	if ud, ok := v.(*glua.LUserData); ok && ud != nil {
		if html, ok := ud.Value.(safeHTML); ok {
			return template.HTML(html.text), nil //nolint:gosec // G203: explicit SafeHTML opt-in by trusted script
		}
	}

	if tbl, ok := v.(*glua.LTable); ok && tbl != nil {
		return luaTableToGo(tbl, seen)
	}

	return conv.ToGo(v)
}

// luaTableToGo mirrors conv.ToGo's table mapping (array when keys are 1..maxn,
// otherwise map[string]any with cycle detection) so nested SafeHTML userdata
// can be restored to template.HTML.
func luaTableToGo(tbl *glua.LTable, seen map[*glua.LTable]struct{}) (any, error) {
	if _, ok := seen[tbl]; ok {
		return nil, errors.New("conv: cyclic table")
	}

	seen[tbl] = struct{}{}
	defer delete(seen, tbl)

	maxn := tbl.MaxN()
	isArray := maxn > 0

	tbl.ForEach(func(k, _ glua.LValue) {
		num, ok := k.(glua.LNumber)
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
			v, err := luaToGoSeen(tbl.RawGetInt(i), seen)
			if err != nil {
				return nil, err
			}

			out = append(out, v)
		}

		return out, nil
	}

	out := make(map[string]any, tbl.Len())

	var convErr error

	tbl.ForEach(func(k, v glua.LValue) {
		if convErr != nil {
			return
		}

		gv, err := luaToGoSeen(v, seen)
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
