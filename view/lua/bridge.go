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

// callTemplate invokes one exported Lua function for a template call and
// applies the (value, err) template return convention.
func (s *scopeEnv) callTemplate(name, label string, args []any) (any, error) {
	results, err := s.invokeRaw(name, label, args, conv.ToLua)
	if err != nil {
		return nil, err
	}

	return templateResult(results, label)
}

// templateResult applies the template boundary return convention: one result
// is the value, two results are (value, err) with Lua nil meaning success, and
// more than two results stay a []any of values. Returned error messages are
// wrapped with label so template errors identify the script and function.
func templateResult(results []any, label string) (any, error) {
	switch len(results) {
	case 0:
		return nil, nil
	case 1:
		return results[0], nil
	case 2:
		if results[1] == nil {
			return results[0], nil
		}

		return nil, fmt.Errorf("view/lua: %s: %v", label, results[1])
	default:
		return results, nil
	}
}

type argConverter func(*glua.LState, any) (glua.LValue, error)

// invokeRaw borrows one state from the owning scope's pool, calls the global
// function name with arguments converted by toLua, and returns every Lua
// result converted to Go without applying the template (value, err)
// convention. Inherited wrappers use it so a script sees the callee's raw
// multiple results.
func (s *scopeEnv) invokeRaw(name, label string, args []any, toLua argConverter) ([]any, error) {
	env, err := s.pool.borrow()
	if err != nil {
		return nil, fmt.Errorf("view/lua: %s: %w", label, err)
	}

	defer s.pool.release(env)

	results, err := callRaw(env, name, args, toLua)
	if err != nil {
		return nil, fmt.Errorf("view/lua: %s: %w", label, err)
	}

	return results, nil
}

// callRaw is the single Lua invocation seam. It pushes the named global
// function and converted arguments onto env's Lua stack, protects the call,
// and converts every returned value to Go without applying the template
// return convention.
func callRaw(env *hexlua.Environment, name string, args []any, toLua argConverter) ([]any, error) {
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

	L.Push(fn)

	for i, arg := range args {
		lv, err := toLua(L, arg)
		if err != nil {
			return nil, fmt.Errorf("argument #%d: %w", i+1, err)
		}

		L.Push(lv)
	}

	if err := L.PCall(len(args), glua.MultRet, nil); err != nil {
		return nil, err
	}

	nret := L.GetTop() - base
	out := make([]any, nret)

	for i := range nret {
		gv, err := luaToGo(L.Get(base + 1 + i))
		if err != nil {
			return nil, fmt.Errorf("result #%d: %w", i+1, err)
		}

		out[i] = gv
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
			nargs := L.GetTop()
			args := make([]any, 0, nargs)

			for i := 1; i <= nargs; i++ {
				value, err := luaToGo(L.Get(i))
				if err != nil {
					L.RaiseError("%s: argument #%d: %v", label, i, err)

					return 0
				}

				args = append(args, value)
			}

			results, err := b.owner.invokeRaw(name, label, args, toLuaPreservingHTML)
			if err != nil {
				L.RaiseError("%v", err)

				return 0
			}

			for _, result := range results {
				lv, convErr := toLuaPreservingHTML(L, result)
				if convErr != nil {
					L.RaiseError("%s: result: %v", label, convErr)

					return 0
				}

				L.Push(lv)
			}

			return len(results)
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
