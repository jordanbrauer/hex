// Package provider wires Lua-scriptable wiki blocks into a hex application.
//
// Register resolves the shared hex/lua environment ("lua" — register
// lua/provider first), installs the "wiki" Lua module, executes every *.lua
// script in Source, and binds the registry as *lua.Blocks under
// "wiki.blocks". Register this provider before wiki/provider: the wiki
// provider soft-resolves the registry and attaches the block extension to
// its markdown pipeline automatically.
package provider

import (
	"fmt"
	"io/fs"

	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
	wikilua "github.com/jordanbrauer/hex/wiki/lua"
)

// Provider loads Lua block scripts and binds the handler registry.
type Provider struct {
	provider.Base

	// Source holds the app's *.lua block scripts. Optional.
	Source fs.FS

	// Binding is the container name for the registry. Defaults to
	// "wiki.blocks".
	Binding string

	// LuaBinding is the container name of the *hex/lua.Environment.
	// Defaults to "lua".
	LuaBinding string

	blocks *wikilua.Blocks
}

// Register installs the wiki Lua module, loads scripts, and binds the
// registry.
func (p *Provider) Register(app provider.Application) error {
	luaBinding := p.LuaBinding
	if luaBinding == "" {
		luaBinding = "lua"
	}

	env, err := container.Make[*hexlua.Environment](app, luaBinding)
	if err != nil {
		return fmt.Errorf("wiki/lua/provider: resolve %q (register lua/provider first): %w", luaBinding, err)
	}

	p.blocks = wikilua.NewBlocks()

	wikilua.Install(env, p.blocks)

	if p.Source != nil {
		if err := wikilua.LoadFS(env, p.Source); err != nil {
			return err
		}
	}

	binding := p.Binding
	if binding == "" {
		binding = "wiki.blocks"
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.blocks, nil
	})

	return nil
}

// Blocks returns the registry (tests, advanced wiring).
func (p *Provider) Blocks() *wikilua.Blocks { return p.blocks }
