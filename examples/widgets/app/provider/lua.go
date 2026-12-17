package provider

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/lua"
	modelluaprovider "github.com/jordanbrauer/hex/model/lua/provider"
	"github.com/jordanbrauer/hex/provider"
)

// Lua returns the shared Lua environment provider. The REPL, run command, and
// model Lua projection all resolve the same environment.
func Lua() *luaprovider.Provider {
	return &luaprovider.Provider{}
}

// ModelLuaProvider installs the generated widgets Lua module and Teal stub on
// the shared environment using the app's shared dispatcher.
type ModelLuaProvider struct {
	provider.Base
}

// ModelLua returns the model Lua/REPL projection provider.
func ModelLua() *ModelLuaProvider {
	return &ModelLuaProvider{}
}

// Boot resolves the Lua environment, model catalog, and shared dispatcher, then
// installs the model modules with rendered Teal stubs.
func (*ModelLuaProvider) Boot(_ context.Context, app provider.Application) error {
	env, err := container.Make[*lua.Environment](app, "lua")
	if err != nil {
		return fmt.Errorf("model lua: resolve lua environment: %w", err)
	}

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		return fmt.Errorf("model lua: resolve model catalog: %w", err)
	}

	dispatcher, err := container.Make[*model.Dispatcher](app, DispatcherBinding)
	if err != nil {
		return fmt.Errorf("model lua: resolve model dispatcher: %w", err)
	}

	return modelluaprovider.Install(env, catalog, modellua.Options{
		Dispatcher: dispatcher,
	})
}
