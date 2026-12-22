// Package app registers the parity fixture's provider stack.
package app

import (
	"context"

	"github.com/jordanbrauer/hex"
	hexprovider "github.com/jordanbrauer/hex/provider"

	"github.com/jordanbrauer/hex/examples/parity/app/provider"
)

// Providers builds a fresh ordered provider stack. Call it per app boot.
func Providers() []hexprovider.Service {
	return []hexprovider.Service{
		provider.Config(),
		provider.Log(),
		provider.Lua(),
		provider.Database(),
		provider.Cache(),
		provider.Disk(),
		provider.Queue(),
		provider.Session(),
		provider.DataProvider{},
		provider.AuthProvider(),
		provider.Web(),
		provider.View(),
		provider.MCP(),
		provider.Catalog(),
		provider.ModelsProvider{},
		provider.Dispatcher{},
		provider.ModelLua{},
		provider.HTTP{},
		&provider.ReportsProvider{},
		&provider.Routes{},
		provider.Cron(),
		provider.Repl(),
	}
}

// Bootstrap registers every provider and boots the kernel.
func Bootstrap(ctx context.Context, kernel *hex.App) error {
	if err := kernel.Register(Providers()...); err != nil {
		return err
	}

	return kernel.Bootstrap(ctx)
}
