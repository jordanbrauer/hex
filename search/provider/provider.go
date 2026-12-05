// Package provider is the default hex/search service provider.
//
// It reads driver selection from the "search" config namespace, builds
// the driver-selected Opener, and binds it into the container under
// "search". Consumers resolve the Opener and open their own indexes with
// their own schemas — one app may hold several.
package provider

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"

	// Built-in drivers self-register.
	_ "github.com/jordanbrauer/hex/search/memory"
	_ "github.com/jordanbrauer/hex/search/sqlite"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("search/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Provider binds a search.Opener into the container.
type Provider struct {
	provider.Base

	// Namespace is the config namespace read for search settings.
	// Defaults to "search".
	Namespace string

	opener search.Opener
}

// searchConfig mirrors the search config namespace.
type searchConfig struct {
	Driver string `mapstructure:"driver"`
	Path   string `mapstructure:"path"`
}

// Register selects the driver from config and binds the Opener. No index
// I/O happens here — that waits for consumers to Open a schema.
func (p *Provider) Register(app provider.Application) error {
	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("search/provider: resolve config: %w", err)
	}

	ns := p.Namespace
	if ns == "" {
		ns = "search"
	}

	var sc searchConfig
	if err := store.Unmarshal(ns, &sc); err != nil {
		return fmt.Errorf("search/provider: decode namespace %q: %w", ns, err)
	}

	opener, err := search.Open(context.Background(), search.Config{Driver: sc.Driver, Path: sc.Path})
	if err != nil {
		return fmt.Errorf("search/provider: %w", err)
	}

	p.opener = opener

	app.Singleton("search", func(*container.Container) (any, error) {
		return p.opener, nil
	})

	return nil
}
