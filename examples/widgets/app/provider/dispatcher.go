package provider

import (
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/provider"
)

// DispatcherBinding is the container key for the shared *model.Dispatcher.
const DispatcherBinding = "model_dispatcher"

// DispatcherProvider binds one shared action dispatcher over the app catalog.
// The HTTP and Lua projection providers both resolve it, so validation,
// policy, hooks, transactions, and error mapping stay identical.
type DispatcherProvider struct {
	provider.Base
}

// Dispatcher returns the provider that lazily binds the shared dispatcher.
func Dispatcher() *DispatcherProvider {
	return &DispatcherProvider{}
}

// Register binds the dispatcher singleton lazily; the catalog factory is
// resolved from the container handed to the factory, never at Register time.
func (*DispatcherProvider) Register(app provider.Application) error {
	app.Singleton(DispatcherBinding, func(c *container.Container) (any, error) {
		catalog, err := container.Make[*model.Catalog](c, "models")
		if err != nil {
			return nil, err
		}

		return model.NewDispatcher(catalog)
	})

	return nil
}
