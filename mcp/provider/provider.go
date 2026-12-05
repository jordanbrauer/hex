// Package provider is the default hex/mcp service provider.
//
// Register binds a configured *mcp.Server under "mcp" so the app's own
// providers can resolve it and register tools; Boot mounts the server's
// streamable-HTTP handler on the hex/web server (resolved as "http") at
// the configured path. Transport and mounting live here; tool meaning
// stays with the consumer (ADR-0021).
package provider

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/labstack/echo/v4"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("mcp/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Provider binds an MCP server and mounts it on hex/web.
type Provider struct {
	provider.Base

	// Namespace is the config namespace read for MCP settings.
	// Defaults to "mcp".
	Namespace string

	// Binding is the container name for the server. Defaults to "mcp".
	Binding string

	// HTTPBinding is the container name of the *web.Server to mount on.
	// Defaults to "http".
	HTTPBinding string

	server *mcp.Server
}

// mcpConfig mirrors the mcp config namespace.
type mcpConfig struct {
	Name        string `mapstructure:"name"`
	Path        string `mapstructure:"path"`
	Stateless   bool   `mapstructure:"stateless"`
	SniffClient bool   `mapstructure:"sniff_client"`
}

// Register builds the MCP server from config and binds it so consumer
// providers can register tools during their own Register/Boot.
func (p *Provider) Register(app provider.Application) error {
	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("mcp/provider: resolve config: %w", err)
	}

	ns := p.Namespace
	if ns == "" {
		ns = "mcp"
	}

	var mc mcpConfig
	if err := store.Unmarshal(ns, &mc); err != nil {
		return fmt.Errorf("mcp/provider: decode namespace %q: %w", ns, err)
	}

	p.server = mcp.New(mcp.Options{
		Name:        mc.Name,
		Path:        mc.Path,
		Stateful:    !mc.Stateless,
		SniffClient: mc.SniffClient,
	})

	binding := p.Binding
	if binding == "" {
		binding = "mcp"
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.server, nil
	})

	return nil
}

// Boot mounts the streamable-HTTP handler on the hex/web server. Routes
// are registered per method (GET for SSE streams, POST for JSON-RPC,
// DELETE for session teardown) so they coexist with page routes.
func (p *Provider) Boot(ctx context.Context, app provider.Application) error {
	httpBinding := p.HTTPBinding
	if httpBinding == "" {
		httpBinding = "http"
	}

	srv, err := container.Make[*web.Server](app, httpBinding)
	if err != nil {
		return fmt.Errorf("mcp/provider: resolve %q (register web/provider first): %w", httpBinding, err)
	}

	handler := echo.WrapHandler(p.server.Handler())

	path := p.server.Path()
	srv.Echo().GET(path, handler)
	srv.Echo().POST(path, handler)
	srv.Echo().DELETE(path, handler)

	return nil
}
