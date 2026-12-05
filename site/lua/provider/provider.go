// Package provider wires Lua-scriptable site blocks into a hex application.
//
// Register resolves the shared hex/lua environment ("lua" — register
// lua/provider first), installs the "site" Lua module, executes every *.lua
// script in Source, and binds the registry as *lua.Blocks under
// "site.blocks". Register this provider before site/provider: the site
// provider soft-resolves the registry and attaches the block extension to
// its markdown pipeline automatically.
package provider

import (
	"fmt"
	"io/fs"

	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/site/lua"
)

// Provider loads Lua block scripts and binds the handler registry.
type Provider struct {
	provider.Base

	// Source holds the app's *.lua block scripts. Optional.
	Source fs.FS

	// Binding is the container name for the registry. Defaults to
	// "site.blocks".
	Binding string

	// LuaBinding is the container name of the *hex/lua.Environment.
	// Defaults to "lua".
	LuaBinding string

	blocks *lua.Blocks
}

// Register installs the site Lua module, loads scripts, and binds the
// registry.
func (p *Provider) Register(app provider.Application) error {
	luaBinding := p.LuaBinding
	if luaBinding == "" {
		luaBinding = "lua"
	}

	env, err := container.Make[*hexlua.Environment](app, luaBinding)
	if err != nil {
		return fmt.Errorf("site/lua/provider: resolve %q (register lua/provider first): %w", luaBinding, err)
	}

	p.blocks = lua.NewBlocks()

	lua.Install(env, p.blocks)

	if p.Source != nil {
		if err := lua.LoadFS(env, p.Source); err != nil {
			return err
		}
	}

	binding := p.Binding
	if binding == "" {
		binding = "site.blocks"
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.blocks, nil
	})

	return nil
}

// Blocks returns the registry (tests, advanced wiring).
func (p *Provider) Blocks() *lua.Blocks { return p.blocks }
