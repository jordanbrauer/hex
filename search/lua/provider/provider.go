// Package provider installs the hex/search Lua module into the shared
// hex/lua environment.
//
// hex/search/provider binds only a search.Opener — opening an index needs an
// application-specific search.Schema — so the module cannot be installed
// there. This provider instead takes the already-opened search.Index the
// application wants to script:
//
//	idx, err := opener.Open(ctx, schema)
//	if err != nil {
//		return err
//	}
//
//	// in the app's provider registration:
//	&searchluaprovider.Provider{Index: idx},
//
// Register this provider after hex/lua/provider (which binds "lua"). When no
// shared *hex/lua.Environment is bound, Register is a silent no-op, so an
// application can use hex/search without Lua. The application owns the
// index: this provider never closes it.
package provider

import (
	"context"

	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	searchlua "github.com/jordanbrauer/hex/search/lua"
)

// Provider installs the "search" Lua module against a caller-supplied index.
type Provider struct {
	provider.Base

	// Index is the opened index the module reads and writes. Required for
	// the module to do anything; with a nil Index the module still
	// installs and every call reports "no index configured".
	Index search.Index

	// Context, when non-nil, is used for every index operation from Lua.
	// Defaults to context.Background().
	Context context.Context

	// LuaBinding is the container key for the *hex/lua.Environment.
	// Defaults to "lua".
	LuaBinding string
}

// Register installs the module. It is a silent no-op when no shared Lua
// environment is bound; no index I/O happens here.
func (p *Provider) Register(app provider.Application) error {
	luaBinding := p.LuaBinding
	if luaBinding == "" {
		luaBinding = "lua"
	}

	env, err := container.Make[*hexlua.Environment](app, luaBinding)
	if err != nil || env == nil {
		// No shared environment bound: the app is not scriptable, which
		// is not an error. hex/search stays usable without Lua.
		return nil
	}

	bindings := searchlua.Bindings{Index: p.Index, Context: p.Context}

	return searchlua.New(bindings).Install(env)
}

// Compile-time check the provider needs no Shutdown: the index belongs to the
// application, and the shared Lua environment is closed by hex/lua/provider.
var _ provider.Service = (*Provider)(nil)
