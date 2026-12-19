// Package provider installs hex/model Lua modules into the shared hex/lua
// environment.
//
// The provider resolves the container's *model.Catalog and *lua.Environment
// during Boot, after every provider's Register phase has bound them, builds
// the model modules with hex/model/lua, renders their Teal stubs through the
// existing gen machinery, and installs them on the shared environment. The
// REPL and run commands therefore see model actions alongside framework and
// manual application modules.
//
// Register this provider alongside hex/lua/provider and hex/model/provider; no
// Lua environment means a silent no-op, so apps that do not script Lua stay
// unaffected. Model contributions added in another provider's Boot must run
// before this provider's Boot so their models are in the catalog when the Lua
// modules are built.
package provider

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/lua"
	"github.com/jordanbrauer/hex/provider"
)

// Install builds the model Lua adapter from catalog, renders each module's
// Teal stub, sets Module.Stub, and installs the modules on env. Use it when an
// application wires the projection from its own Boot hook instead of the
// bundled Provider.
func Install(env *lua.Environment, catalog *model.Catalog, opts modellua.Options) error {
	adapter, err := modellua.New(catalog, opts)
	if err != nil {
		return fmt.Errorf("model/lua/provider: %w", err)
	}

	for _, module := range adapter.Modules() {
		source, err := gen.RenderStub(module)
		if err != nil {
			return fmt.Errorf("model/lua/provider: render stub for %q: %w", module.Name, err)
		}

		module.Stub = source
	}

	if err := adapter.Install(env); err != nil {
		return fmt.Errorf("model/lua/provider: %w", err)
	}

	return nil
}

// Provider installs the app's model modules on the shared Lua environment.
type Provider struct {
	provider.Base

	// Models restricts which registered model names are exposed. Empty exposes
	// every registered model.
	Models []string

	// Actions optionally whitelists action names per model name.
	Actions map[string][]string

	// Dispatcher is the shared action dispatcher to call. Nil builds a default
	// dispatcher over the catalog.
	Dispatcher *model.Dispatcher

	// Context is the base context passed to model dispatches. Nil uses
	// context.Background(). Set a context carrying auth.System (and/or an
	// auth.Authorizer) when REPL and Lua model actions should run with a
	// system or application identity instead of anonymous.
	Context context.Context

	// ModelBinding is the container key for the *model.Catalog. Defaults to
	// "models".
	ModelBinding string

	// LuaBinding is the container key for the *lua.Environment. Defaults to
	// "lua".
	LuaBinding string
}

// Boot resolves the shared Lua environment and model catalog, then installs
// the model modules. It performs no work in Register, so provider ordering
// between container-bound catalogs and the Lua environment does not trap
// bootstrap. A missing Lua environment is a silent no-op.
func (p *Provider) Boot(_ context.Context, app provider.Application) error {
	luaBinding := p.LuaBinding
	if luaBinding == "" {
		luaBinding = "lua"
	}

	env, err := container.Make[*lua.Environment](app, luaBinding)
	if err != nil || env == nil {
		return nil
	}

	modelBinding := p.ModelBinding
	if modelBinding == "" {
		modelBinding = "models"
	}

	catalog, err := container.Make[*model.Catalog](app, modelBinding)
	if err != nil {
		return fmt.Errorf("model/lua/provider: resolve catalog %q: %w", modelBinding, err)
	}

	if catalog == nil {
		return fmt.Errorf("model/lua/provider: catalog %q is nil", modelBinding)
	}

	return Install(env, catalog, modellua.Options{
		Dispatcher: p.Dispatcher,
		Models:     p.Models,
		Actions:    p.Actions,
		Context:    p.Context,
	})
}

// Compile-time confirmation the provider participates in the service lifecycle.
var _ provider.Service = (*Provider)(nil)
