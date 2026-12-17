package provider

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/http"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
)

// HTTPProvider mounts the model HTTP/OpenAPI projection on the app's Echo
// server. Routes and /openapi.json are generated from the same cached model
// metadata and call the shared dispatcher.
type HTTPProvider struct {
	provider.Base
}

// ModelHTTP returns the model HTTP/OpenAPI projection provider.
func ModelHTTP() *HTTPProvider {
	return &HTTPProvider{}
}

// Boot builds the adapter from the catalog and shared dispatcher and mounts it
// on the server. Raw Echo routes can coexist on the same server.
func (*HTTPProvider) Boot(_ context.Context, app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return fmt.Errorf("model http: resolve server: %w", err)
	}

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		return fmt.Errorf("model http: resolve model catalog: %w", err)
	}

	dispatcher, err := container.Make[*model.Dispatcher](app, DispatcherBinding)
	if err != nil {
		return fmt.Errorf("model http: resolve model dispatcher: %w", err)
	}

	adapter, err := modelhttp.New(catalog, modelhttp.Options{
		Dispatcher:  dispatcher,
		Title:       "Widgets Model API",
		Version:     "1.0.0",
		Description: "Programmatic OpenAPI 3.1 generated from the consumer Widget model metadata.",
	})
	if err != nil {
		return fmt.Errorf("model http: build adapter: %w", err)
	}

	return adapter.Mount(server)
}
