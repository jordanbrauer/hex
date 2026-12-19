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
// Request-scoped CSRF helpers are injected for every provider: csrfToken
// renders the session-bound token (for a meta tag, or empty when no
// session/CSRF middleware is configured) and csrfField renders the hidden
// _csrf input for forms. They resolve against the active render's Echo
// context, so gotmpl and Pug/Jade layouts get the current session's token
// without app code and degrade to inert empty values in no-auth apps.
//
// Any provider that wants to reach the engine directly (rare —
// usually you use c.Render on *echo.Context) resolves *view.Engine
// from the container under "view".
//
// Pug/Jade templates remain opt-in through Options. When registering ".pug"
// or ".jade", bind the preprocessor to an FS-aware compiler over the
// provider's filesystem and scan root so include/extends resolve through the
// embedded or directory FS:
//
//	compiler := viewjade.New(p.FS, viewjade.WithDir(p.Dir))
//	Options: []view.Option{
//	    view.WithPreprocessor(".pug", compiler.Preprocess),
//	}
package provider

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/session/http"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
	"github.com/jordanbrauer/hex/view/lua"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/csrf"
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

	// Options are applied last to the view bundle, after the provider's Dir
	// and injected asset func. A consumer func with the same name wins over
	// the injected asset func(); WithFuncs accumulates, so unrelated consumer
	// funcs remain registered.
	Options []view.Option

	engine  *view.Engine
	scripts *lua.Loader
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

	scripts, err := lua.LoadDir(p.FS, p.Dir)
	if err != nil {
		return fmt.Errorf("view/provider: load template scripts: %w", err)
	}

	bundle := view.Bundle{
		Templates:    p.FS,
		Dir:          p.Dir,
		Funcs:        jade.RuntimeFuncMap(),
		RequestFuncs: csrfFuncs,
		Scopes:       scripts.Scopes(),
		Options:      p.Options,
	}

	// Optional dependency: a built frontend. Its absence is the normal case
	// for an app that serves only hand-authored files.
	if assets, err := container.Make[*asset.Assets](app, assetsBinding); err == nil {
		bundle.Asset = assets.URL
	}

	engine, err := view.NewBundle(bundle)
	if err != nil {
		_ = scripts.Close()

		return fmt.Errorf("view/provider: build engine: %w", err)
	}

	server, err := container.Make[*web.Server](app, webBinding)
	if err != nil {
		_ = scripts.Close()

		return fmt.Errorf("view/provider: resolve %q: %w", webBinding, err)
	}

	p.engine = engine
	p.scripts = scripts

	server.Echo().Renderer = engine

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.engine, nil
	})

	return nil
}

// csrfFuncs resolves the CSRF view helpers against one render's Echo context.
// Without session middleware both helpers are inert: token is empty and field
// is empty, so templates render safely in apps that never configured auth or
// CSRF. Errors bubble through html/template without ever including a token.
func csrfFuncs(c *echo.Context) template.FuncMap {
	return template.FuncMap{
		"csrfToken": func() (string, error) { return csrfToken(c) },
		"csrfField": func() (template.HTML, error) { return csrfField(c) },
	}
}

func hasSessionMiddleware(c *echo.Context) bool {
	if c == nil || c.Request() == nil {
		return false
	}

	_, ok := sessionhttp.CookieConfigFromContext(c.Request().Context())

	return ok
}

func csrfToken(c *echo.Context) (string, error) {
	if !hasSessionMiddleware(c) {
		return "", nil
	}

	return csrf.Token(c)
}

func csrfField(c *echo.Context) (template.HTML, error) {
	if !hasSessionMiddleware(c) {
		return "", nil
	}

	return csrf.Field(c)
}

// Shutdown releases the Lua states pooled by template scripts. Render through
// the engine before shutting the kernel down.
func (p *Provider) Shutdown(_ context.Context, _ provider.Application) error {
	if p.scripts == nil {
		return nil
	}

	return p.scripts.Close()
}
