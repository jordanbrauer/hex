// Package provider installs a hex/view Engine as the *web.Server's
// echo.Renderer and binds the engine under "view" in the container.
//
// Register order:
//
//	provider.Web(),   // binds *web.Server under "http" (and "assets")
//	provider.View(),  // this — resolves "http", installs renderer
//
// This provider must register after hex/web/provider: it resolves "http"
// during its own Register and fails without it. When web/provider also bound a
// built frontend as "assets", this provider injects the standard `asset`
// template func, resolving names through asset.Assets.URL. Without an
// "assets" binding the engine is built with no asset func — the optional
// dependency, not an error — so an app with only hand-authored files renders
// unchanged.
//
// Any provider that wants to reach the engine directly (rare —
// usually you use c.Render on *echo.Context) resolves *view.Engine
// from the container under "view".
package provider

import (
	"errors"
	"fmt"
	"html/template"
	"io/fs"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/web"
)

// assetsBinding is the shared container key the web provider binds the built
// frontend under. Its absence is not an error.
const assetsBinding = "assets"

// Provider wires a *view.Engine into the container and installs it as
// the echo.Renderer on the *web.Server bound under WebBinding.
type Provider struct {
	provider.Base

	// Binding is the container key for the *view.Engine. Defaults to
	// "view".
	Binding string

	// WebBinding is the container key for the *web.Server the engine
	// attaches to. Defaults to "http".
	WebBinding string

	// FS is the fs.FS containing template files. Typically an
	// //go:embed of web/views/. Required.
	FS fs.FS

	// Dir is the subdirectory within FS to scan. Empty means the
	// root.
	Dir string

	// Options are passed to view.New after the provider's injected funcs. A
	// consumer func with the same name wins over the injected asset func();
	// WithFuncs accumulates, so unrelated consumer funcs remain registered.
	Options []view.Option

	engine *view.Engine
}

// Register builds the engine and installs it on the server.
func (p *Provider) Register(app provider.Application) error {
	binding := p.Binding
	if binding == "" {
		binding = "view"
	}

	webBinding := p.WebBinding
	if webBinding == "" {
		webBinding = "http"
	}

	if p.FS == nil {
		return errors.New("view/provider: FS is nil")
	}

	opts := make([]view.Option, 0, len(p.Options)+2)
	if p.Dir != "" {
		opts = append(opts, view.WithDir(p.Dir))
	}

	// Optional dependency: a built frontend. Its absence is the normal case
	// for an app that serves only hand-authored files.
	if assets, err := container.Make[*asset.Assets](app, assetsBinding); err == nil {
		opts = append(opts, view.WithFuncs(template.FuncMap{"asset": assets.URL}))
	}

	// Consumer options come last so an app func with the same name wins;
	// view.WithFuncs merges, so the injected asset() survives either way.
	opts = append(opts, p.Options...)

	engine, err := view.New(p.FS, opts...)
	if err != nil {
		return fmt.Errorf("view/provider: build engine: %w", err)
	}

	p.engine = engine

	server, err := container.Make[*web.Server](app, webBinding)
	if err != nil {
		return fmt.Errorf("view/provider: resolve %q: %w", webBinding, err)
	}

	server.Echo().Renderer = engine

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.engine, nil
	})

	return nil
}
