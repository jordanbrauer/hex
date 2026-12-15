// Package app wires the example's service providers into the hex kernel.
package app

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/log"

	"github.com/jordanbrauer/hex/examples/jade-lua/app/provider"
)

// Boot registers the providers in boot order.
func Boot(kernel *hex.App) error {
	log.Init()

	return kernel.Register(
		provider.Config(),
		provider.Log(),
		provider.Web(),
		provider.View(),
		&provider.Routes{},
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
