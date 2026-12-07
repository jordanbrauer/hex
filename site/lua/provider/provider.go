// Package provider wires Lua-scriptable site blocks, filters and actions into
// a hex application.
//
// Register resolves the shared hex/lua environment ("lua" — register
// lua/provider first), installs the "site" Lua module (site/lua), executes every
// *.lua script in Source, and binds the block registry as *lua.Blocks under
// "site.blocks". The site provider soft-resolves that binding at Boot and
// attaches the block extension to its markdown pipeline automatically.
//
// Register this provider **after** site/provider: the site provider binds the
// hook registry as "site.hooks" in Register, hands it to the module, and freezes
// it at Boot. Scripts load in this provider's Register — between those two
// points — so a site.filter or site.action call lands before the first build. A
// Lua filter/action script registered without site/provider still adds blocks,
// but site.filter and site.action return an error naming the missing binding.
//
// The ordering is the reverse of the block-only era, when site/provider resolved
// "site.blocks" during Register and had to come second. Blocks now resolve at
// Boot; hooks must exist at script-load time.
package provider

import (
	"fmt"
	"io/fs"

	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
)

// Provider loads Lua site scripts and binds the block registry.
type Provider struct {
	provider.Base

	// Source holds the app's *.lua scripts. Optional.
	Source fs.FS

	// Binding is the container name for the block registry. Defaults to
	// "site.blocks".
	Binding string

	// LuaBinding is the container name of the *hex/lua.Environment.
	// Defaults to "lua".
	LuaBinding string

	// HooksBinding is the container name of the *hooks.Registry site.filter
	// and site.action register into. Defaults to "site.hooks"; absent (no
	// site/provider) leaves the two functions reporting the missing
	// binding while site.block keeps working.
	HooksBinding string

	blocks *lua.Blocks
	hooks  *hooks.Registry
}

// Register installs the site Lua module, loads scripts, and binds the block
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

	hooksBinding := p.HooksBinding
	if hooksBinding == "" {
		hooksBinding = "site.hooks"
	}

	// Soft dependency: the site provider binds this in its Register when the
	// documented provider order is respected. Its factory returns the
	// registry unconditionally, so an absent binding is the only failure
	// mode worth handling; scripts loaded without it report site.hooks.
	registry, _ := container.Make[*hooks.Registry](app, hooksBinding)

	p.blocks = lua.NewBlocks()
	p.hooks = registry

	module := lua.New(lua.Bindings{Blocks: p.blocks, Hooks: registry})
	if err := module.Install(env); err != nil {
		return fmt.Errorf("site/lua/provider: install site module: %w", err)
	}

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

// Blocks returns the block registry (tests, advanced wiring).
func (p *Provider) Blocks() *lua.Blocks { return p.blocks }

// Hooks returns the hook registry scripts registered into, or nil when no
// site/provider was registered first.
func (p *Provider) Hooks() *hooks.Registry { return p.hooks }
