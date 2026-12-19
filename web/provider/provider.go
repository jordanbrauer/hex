// Package provider is the default hex/web service provider.
//
// It reads server config, constructs a hex/web.Server, binds it into
// the container under "http", starts it in a background goroutine
// during Boot, and gracefully shuts it down during Shutdown.
//
// When a built frontend is configured through Assets (or constructed by
// AssetsFrom), Register also mounts its handler under Assets.Prefix() —
// normally "/assets/" — and binds the *asset.Assets under "assets" so other
// packages resolve the same set. The provider owns no public directory:
// hand-authored files and the SPA fallback stay with Server.Static, which the
// application mounts itself.
//
// Error-boundary composition is explicit: Provider.ErrorMapping,
// ErrorReporter, and ErrorRenderer (and their ExtraOptions equivalents) layer
// onto the constructed web.Server without global state. Config carries only
// the server settings; application-specific error policy stays in code.
//
// Provider order: register this provider before any provider that resolves
// "http" or "assets" during its own Register. Scaffolded route providers resolve
// "http" in Register, and view/provider resolves "http" to install the renderer
// and, when the app has built assets, "assets" to inject the asset() template
// func. A provider that only resolves "http" during Boot can register later.
//
// Consumers that register routes from another provider therefore list that
// provider after this one; a provider may also hold a reference to the *Server
// through a factory-level closure instead of resolving "http".
package provider

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	hexerrors "github.com/jordanbrauer/hex/errors"
	hexlog "github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
)

// assetsBinding is the container key the configured asset set is bound under.
// It is a shared contract: view/provider injects asset() from it, and
// site/provider serves its documentation site from it (the theme's assets
// layered underneath).
const assetsBinding = "assets"

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("web/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Provider wires a *web.Server into the container.
type Provider struct {
	provider.Base

	// Binding is the container name. Defaults to "http".
	Binding string

	// Namespace is the config namespace read for server settings.
	// Defaults to "server".
	Namespace string

	// ExtraOptions extend the web.Options built from config.
	ExtraOptions web.Options

	// ErrorMapping overrides the default HTTP status and/or title for
	// canonical error codes. It is layered over ExtraOptions.ErrorMapping.
	ErrorMapping map[hexerrors.Code]web.ErrorMapping

	// ErrorReporter reports every handled HTTP error once; nil uses the
	// default canonical hex/log + hex/telemetry reporter (or
	// ExtraOptions.ErrorReporter when set).
	ErrorReporter web.ErrorReporter

	// ErrorRenderer overrides how errors are rendered (for example a themed
	// HTML 500 page); nil uses problem+json (or ExtraOptions.ErrorRenderer
	// when set).
	ErrorRenderer web.ErrorRenderer

	// Assets is the application's built frontend asset set. When non-nil,
	// Register mounts its handler under Assets.Prefix() and binds it as
	// "assets". Nil is valid: the app has no built frontend, and
	// hand-authored public files go through web.Server.Static.
	Assets *asset.Assets

	// AssetsFrom builds the asset set during Register when Assets is nil.
	// Use it when the source is itself a container binding — a configured
	// hex/disk disk, for example — so application code never hard-codes an
	// OS path. Returning (nil, nil) leaves the app without built assets; an
	// error aborts Register.
	AssetsFrom func(app provider.Application) (*asset.Assets, error)

	// Configure runs at the end of Register — receives the Server for
	// server-level adjustments (middleware, CORS, health hooks) before
	// the Server is bound into the container and Boot starts the
	// listener. Application routes belong in a provider that resolves
	// the "http" binding, as the package documentation describes.
	Configure func(*web.Server) error

	server  *web.Server
	errored chan error
}

// Register constructs the Server and binds it.
func (p *Provider) Register(app provider.Application) error {
	binding := p.Binding
	if binding == "" {
		binding = "http"
	}

	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("web/provider: resolve config: %w", err)
	}

	opts := p.buildOptions(store)
	if err := validateCORS(opts); err != nil {
		return fmt.Errorf("web/provider: %w", err)
	}

	p.server = web.New(opts)

	assets, err := p.assetSet(app)
	if err != nil {
		return err
	}

	if assets != nil {
		handler := echo.WrapHandler(assets.Handler())
		p.server.Echo().GET(assets.Prefix()+"*", handler)
		p.server.Echo().HEAD(assets.Prefix()+"*", handler)

		app.Singleton(assetsBinding, func(*container.Container) (any, error) {
			return assets, nil
		})
	}

	if p.Configure != nil {
		if err := p.Configure(p.server); err != nil {
			return err
		}
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.server, nil
	})

	return nil
}

// Boot starts the server in a goroutine so Bootstrap returns
// promptly. Real listener errors (bind failure, etc.) surface via
// Shutdown when the caller drains the error channel.
func (p *Provider) Boot(ctx context.Context, app provider.Application) error {
	p.errored = make(chan error, 1)

	go func() {
		if err := p.server.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			hexlog.Error("web/provider: server exited", "error", err)
			p.errored <- err

			return
		}

		p.errored <- nil
	}()

	return nil
}

// Shutdown drains the server. If Start failed early, returns that
// error; otherwise returns Server.Shutdown's error.
func (p *Provider) Shutdown(ctx context.Context, app provider.Application) error {
	if p.server == nil {
		return nil
	}

	if err := p.server.Shutdown(ctx); err != nil {
		return err
	}

	// Drain any error that Start reported before Shutdown was called.
	select {
	case err := <-p.errored:
		return err
	default:
		return nil
	}
}

// assetSet returns the configured asset set, constructing it through
// AssetsFrom when Assets is nil. A nil result means the app has no built
// frontend.
func (p *Provider) assetSet(app provider.Application) (*asset.Assets, error) {
	if p.Assets != nil {
		return p.Assets, nil
	}

	if p.AssetsFrom == nil {
		return nil, nil
	}

	assets, err := p.AssetsFrom(app)
	if err != nil {
		return nil, fmt.Errorf("web/provider: build assets: %w", err)
	}

	return assets, nil
}

// buildOptions reads config into a web.Options and layers ExtraOptions
// on top. Config keys used:
//
//	<ns>.address, <ns>.read_timeout, <ns>.write_timeout,
//	<ns>.idle_timeout, <ns>.health_path, <ns>.ready_path,
//	<ns>.cors (bool), <ns>.disable_request_id (bool),
//	<ns>.disable_recover (bool), <ns>.disable_logger (bool),
//	<ns>.disable_security_headers (bool), <ns>.security_headers.*
func (p *Provider) buildOptions(store *config.Store) web.Options {
	ns := p.Namespace
	if ns == "" {
		ns = "server"
	}

	opts := web.Options{
		Address:          fallback(store.String(ns+".address"), p.ExtraOptions.Address),
		Listener:         p.ExtraOptions.Listener,
		ReadTimeout:      firstDuration(store.Duration(ns+".read_timeout"), p.ExtraOptions.ReadTimeout),
		WriteTimeout:     firstDuration(store.Duration(ns+".write_timeout"), p.ExtraOptions.WriteTimeout),
		IdleTimeout:      firstDuration(store.Duration(ns+".idle_timeout"), p.ExtraOptions.IdleTimeout),
		HealthPath:       fallback(store.String(ns+".health_path"), p.ExtraOptions.HealthPath),
		ReadyPath:        fallback(store.String(ns+".ready_path"), p.ExtraOptions.ReadyPath),
		CORS:             store.Bool(ns+".cors") || p.ExtraOptions.CORS,
		DisableRequestID: store.Bool(ns+".disable_request_id") || p.ExtraOptions.DisableRequestID,
		DisableRecover:   store.Bool(ns+".disable_recover") || p.ExtraOptions.DisableRecover,
		DisableLogger:    store.Bool(ns+".disable_logger") || p.ExtraOptions.DisableLogger,

		DisableSecurityHeaders: store.Bool(ns+".disable_security_headers") || p.ExtraOptions.DisableSecurityHeaders,

		// The Configure hook covers structural extras (ReadyFn, custom
		// CORSConfig, custom Transport). These are not string-typed and
		// cannot come from config.
		ReadyFn:    p.ExtraOptions.ReadyFn,
		CORSConfig: p.ExtraOptions.CORSConfig,

		// Error boundary hooks are explicit Go composition, not config.
		// Provider fields win over ExtraOptions when both are set.
		ErrorMapping:  mergeErrorMapping(p.ExtraOptions.ErrorMapping, p.ErrorMapping),
		ErrorReporter: firstErrorReporter(p.ErrorReporter, p.ExtraOptions.ErrorReporter),
		ErrorRenderer: firstErrorRenderer(p.ErrorRenderer, p.ExtraOptions.ErrorRenderer),
	}

	if p.ExtraOptions.SecurityHeaders != nil {
		headers := *p.ExtraOptions.SecurityHeaders
		opts.SecurityHeaders = &headers
	} else {
		opts.SecurityHeaders = securityHeadersFromConfig(store, ns)
	}

	return opts
}

func securityHeadersFromConfig(store *config.Store, ns string) *web.SecurityHeaders {
	headers := web.DefaultSecurityHeaders()
	prefix := ns + ".security_headers."

	if store.Has(prefix+"hsts") && !store.Bool(prefix+"hsts") {
		headers.DisableHSTS = true
	}

	if store.Has(prefix + "hsts_max_age") {
		if duration := store.Duration(prefix + "hsts_max_age"); duration != 0 {
			headers.HSTSMaxAge = duration
		}
	}

	if store.Has(prefix + "hsts_include_subdomains") {
		headers.HSTSIncludeSubDomains = store.Bool(prefix + "hsts_include_subdomains")
	}

	if store.Has(prefix + "hsts_preload") {
		headers.HSTSPreload = store.Bool(prefix + "hsts_preload")
	}

	if store.Has(prefix + "trust_proxy") {
		headers.TrustProxy = store.Bool(prefix + "trust_proxy")
	}

	if store.Has(prefix + "content_type_options") {
		headers.ContentTypeOptions = store.String(prefix + "content_type_options")
	}

	if store.Has(prefix + "referrer_policy") {
		headers.ReferrerPolicy = store.String(prefix + "referrer_policy")
	}

	if store.Has(prefix + "frame_options") {
		headers.FrameOptions = store.String(prefix + "frame_options")
	}

	if store.Has(prefix + "content_security_policy") {
		headers.ContentSecurityPolicy = store.String(prefix + "content_security_policy")
	}

	return &headers
}

func validateCORS(opts web.Options) error {
	if opts.CORSConfig == nil {
		return nil
	}

	return web.ValidateCORSConfig(*opts.CORSConfig)
}

func mergeErrorMapping(base, override map[hexerrors.Code]web.ErrorMapping) map[hexerrors.Code]web.ErrorMapping {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}

	out := make(map[hexerrors.Code]web.ErrorMapping, len(base)+len(override))

	for code, mapped := range base {
		out[code] = mapped
	}

	for code, mapped := range override {
		merged := out[code]
		if mapped.Status != 0 {
			merged.Status = mapped.Status
		}

		if mapped.Title != "" {
			merged.Title = mapped.Title
		}

		out[code] = merged
	}

	return out
}

func firstErrorReporter(primary, secondary web.ErrorReporter) web.ErrorReporter {
	if primary != nil {
		return primary
	}

	return secondary
}

func firstErrorRenderer(primary, secondary web.ErrorRenderer) web.ErrorRenderer {
	if primary != nil {
		return primary
	}

	return secondary
}

// fallback returns primary if non-empty; otherwise secondary.
func fallback(primary, secondary string) string {
	if primary != "" {
		return primary
	}

	return secondary
}

// firstDuration returns the first non-zero duration.
func firstDuration(primary, secondary time.Duration) time.Duration {
	if primary > 0 {
		return primary
	}

	return secondary
}

// Compile-time confirmation the provider participates in shutdown.
var _ provider.Shutdowner = (*Provider)(nil)
