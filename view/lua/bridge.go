package lua

import (
	"fmt"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/conv"
)

// wrapTemplateFunc turns one Lua function global into a Go template func. It
// currently exposes the minimum bridge needed for template calls: arguments
// and results convert through hex/lua/conv, multiple results arrive as []any,
// and Lua runtime or conversion failures return a Go error. TASK-173 extends
// this seam with the documented (value, err) convention, SafeHTML, caching,
// and per-scope state pooling.
func wrapTemplateFunc(scope *scopeEnv, source, name string, fn *glua.LFunction) func(...any) (any, error) {
	label := source + ": " + name

	return func(args ...any) (any, error) {
		results, err := callFunction(scope.env, fn, label, args)
		if err != nil {
			return nil, err
		}

		return collapseResults(results), nil
	}
}

// wrapInheritedFunc exposes a parent scope's Lua function in a child scope's
// environment. Calls cross states through Go conversion, so a parent function
// keeps resolving its own scope's globals instead of the child's shadows.
func wrapInheritedFunc(target *scopeEnv, owner *scopeEnv, fn *glua.LFunction, label string) *glua.LFunction {
	return target.env.L.NewFunction(func(L *glua.LState) int {
		nargs := L.GetTop()
		args := make([]any, 0, nargs)

		for i := 1; i <= nargs; i++ {
			value, err := conv.ToGo(L.Get(i))
			if err != nil {
				L.RaiseError("%s: argument #%d: %v", label, i, err)

				return 0
			}

			args = append(args, value)
		}

		results, err := callFunction(owner.env, fn, label, args)
		if err != nil {
			L.RaiseError("%v", err)

			return 0
		}

		for _, result := range results {
			lv, convErr := conv.ToLua(L, result)
			if convErr != nil {
				L.RaiseError("%s: result: %v", label, convErr)

				return 0
			}

			L.Push(lv)
		}

		return len(results)
	})
}

// callFunction is the single Lua invocation seam. It pushes fn and converted
// arguments onto env's Lua stack, protects the call, and converts every
// returned value to Go. Errors include label (script path and function name).
func callFunction(env *hexlua.Environment, fn *glua.LFunction, label string, args []any) ([]any, error) {
	if env == nil || env.L == nil {
		return nil, fmt.Errorf("view/lua: %s: Lua environment is closed", label)
	}

	L := env.L
	base := L.GetTop()
	defer L.SetTop(base)

	L.Push(fn)

	for i, arg := range args {
		lv, err := conv.ToLua(L, arg)
		if err != nil {
			return nil, fmt.Errorf("view/lua: %s: argument #%d: %w", label, i+1, err)
		}

		L.Push(lv)
	}

	if err := L.PCall(len(args), glua.MultRet, nil); err != nil {
		return nil, fmt.Errorf("view/lua: %s: %w", label, err)
	}

	nret := L.GetTop() - base
	raw := make([]glua.LValue, nret)

	for i := range nret {
		raw[i] = L.Get(base + 1 + i)
	}

	L.SetTop(base)

	out := make([]any, nret)

	for i, value := range raw {
		gv, err := conv.ToGo(value)
		if err != nil {
			return nil, fmt.Errorf("view/lua: %s: result #%d: %w", label, i+1, err)
		}

		out[i] = gv
	}

	return out, nil
}

func collapseResults(results []any) any {
	switch len(results) {
	case 0:
		return nil
	case 1:
		return results[0]
	default:
		return results
	}
}
