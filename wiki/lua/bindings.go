package lua

import (
	"fmt"
	"io/fs"
	"strings"

	glua "github.com/yuin/gopher-lua"

	hexlua "github.com/jordanbrauer/hex/lua"
)

// Install preloads a "wiki" module into env exposing block registration:
//
//	local wiki = require("wiki")
//	wiki.block("greeting", function(ctx)
//	  return "<p>Hello " .. ctx.args .. "</p>"
//	end)
//
// The handler receives a table {name, args, body} and must return a string of
// HTML, which replaces the block verbatim.
func Install(env *hexlua.Environment, blocks *Blocks) {
	env.PreloadModule("wiki", func(L *glua.LState) int {
		mod := L.SetFuncs(L.NewTable(), map[string]glua.LGFunction{
			"block": func(L *glua.LState) int {
				name := L.CheckString(1)
				fn := L.CheckFunction(2)

				blocks.Register(name, func(ctx BlockContext) (string, error) {
					table := L.NewTable()
					table.RawSetString("name", glua.LString(ctx.Name))
					table.RawSetString("args", glua.LString(ctx.Args))
					table.RawSetString("body", glua.LString(ctx.Body))

					if err := L.CallByParam(glua.P{Fn: fn, NRet: 1, Protect: true}, table); err != nil {
						return "", err
					}

					ret := L.Get(-1)
					L.Pop(1)

					out, ok := ret.(glua.LString)
					if !ok {
						return "", fmt.Errorf("block %q handler returned %s, want string HTML", name, ret.Type())
					}

					return string(out), nil
				})

				return 0
			},
		})

		L.Push(mod)

		return 1
	})
}

// LoadFS executes every *.lua file under fsys in lexical path order, so
// scripts can require("wiki") and register handlers. Load it after Install
// and before the site builds.
func LoadFS(env *hexlua.Environment, fsys fs.FS) error {
	if fsys == nil {
		return nil
	}

	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".lua") {
			return nil
		}

		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("wiki/lua: read %s: %w", p, err)
		}

		if err := env.ExecString(string(src), p); err != nil {
			return fmt.Errorf("wiki/lua: %s: %w", p, err)
		}

		return nil
	})
}
