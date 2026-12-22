package provider

import (
	"context"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	modelhttp "github.com/jordanbrauer/hex/model/http"
	modellua "github.com/jordanbrauer/hex/model/lua"
	modelluaprovider "github.com/jordanbrauer/hex/model/lua/provider"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
)

// HTTP mounts the model HTTP routes and generated OpenAPI 3.1 document.
type HTTP struct {
	provider.Base
}

// Boot builds the model HTTP adapter and mounts it on the web server.
func (HTTP) Boot(_ context.Context, app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		return err
	}

	dispatcher, err := container.Make[*model.Dispatcher](app, DispatcherBinding)
	if err != nil {
		return err
	}

	adapter, err := modelhttp.New(catalog, modelhttp.Options{
		Dispatcher:  dispatcher,
		Title:       "Parity Model API",
		Version:     "1.0.0",
		Description: "Programmatic OpenAPI 3.1 generated from the Project and Task models.",
	})
	if err != nil {
		return err
	}

	return adapter.Mount(server)
}

// ModelLua installs model modules on the shared Lua environment under an
// authorized system context.
type ModelLua struct {
	provider.Base
}

// Boot resolves the environment, catalog, and dispatcher, then installs the
// Project and Task Lua modules and Teal stubs.
func (ModelLua) Boot(_ context.Context, app provider.Application) error {
	env, err := container.Make[*lua.Environment](app, "lua")
	if err != nil {
		return err
	}

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		return err
	}

	dispatcher, err := container.Make[*model.Dispatcher](app, DispatcherBinding)
	if err != nil {
		return err
	}

	return modelluaprovider.Install(env, catalog, modellua.Options{
		Dispatcher: dispatcher,
		Context:    SystemContext(),
	})
}
