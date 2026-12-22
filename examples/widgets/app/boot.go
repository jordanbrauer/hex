// Package app wires the example application's service providers into the
// hex kernel.
package app

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/log"

	"github.com/jordanbrauer/hex/examples/widgets/app/provider"
)

// Boot registers the providers in boot order. hex make model inserts new
// catalog registrations above the `// hex:providers` marker below. Do not
// remove the marker.
//
// Order matters: config loads first, log reads config, database opens SQLite
// and runs migrations in Boot before ModelsProvider.Boot constructs the modelsql
// repository and registers the model catalog.
// The Lua/HTTP projections boot after the catalog, repository, and shared
// dispatcher exist.
func Boot(kernel *hex.App) error {
	log.Init()

	return kernel.Register(
		provider.Config(),
		provider.Log(),
		provider.Lua(),
		provider.Database(),
		provider.Models(),
		provider.Dispatcher(),
		provider.ModelLua(),
		provider.Web(),
		provider.ModelHTTP(),
		// hex:providers

		provider.Repl(),
	)
}

// Bootstrap registers and boots the app.
func Bootstrap(ctx context.Context, kernel *hex.App) error {
	if err := Boot(kernel); err != nil {
		return fmt.Errorf("register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	return nil
}
