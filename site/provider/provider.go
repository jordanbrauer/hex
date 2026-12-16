// Package provider is the default hex/site service provider.
//
// Register wires a site.Site from the consumer-supplied content FS and the
// "site" config namespace, binds the build-pipeline hook registry as
// "site.hooks", and binds the site and theme renderer into the container
// ("site" for the *site.Site, "site.renderer" for the *render.Renderer). Boot
// freezes the registry, attaches the Lua block extension when a block registry
// is bound ("site.blocks" — resolved at Boot, because site/lua/provider
// registers after this provider), resolves the asset set (explicit Assets,
// else the shared "assets" binding, else the theme's own files), builds the
// first snapshot — so Go filters and Lua filters/actions registered by
// providers after this one are part of the very first build — mounts the
// rendered routes, including the provider-owned GET /stats page, which themes
// render through their "stats" template, the search index, the link graph
// (GET /api/graph, the same payload `hex gen docs` writes as graph.json),
// the optional API docs page at /api with its local OpenAPI spec artifact when
// configured, and the resolved asset set on the hex/web server ("http"). A retired route
// declared through an entry's redirect_from frontmatter, a site config
// [[redirects]] declaration, or the provider's Redirects field answers 301 to
// the page that replaced it. 5xx responses
// render the theme's "500" page when the theme ships one, and fall back to
// echo's default error response when it does not. Shutdown closes the site's
// search index.
//
// Assets: an explicit Assets field wins over the container's "assets"
// binding (bound by hex/web/provider); when neither supplies a set, the
// theme's own static files are served alone, and a theme with no assets mounts
// no asset route at all. Either way the theme's files are the fallback
// layer, so a project frontend overrides a same-named theme asset. This
// matches the static export's copy order. The resolved set's prefix is also
// the route tree redirect validation reserves, so a custom asset prefix never
// needs a separate config key.
//
// Provider order: register site/provider **before** hex/site/lua/provider.
// This provider's Register binds "site.hooks"; the Lua provider's Register
// loads the app's scripts into that registry; Boot freezes it. A Lua provider
// registered first would find no registry, and its site.filter/site.action
// calls would report the missing binding. Block-only apps are unaffected —
// "site.blocks" is a soft dependency, and a Go-only app keeps the default
// empty registry. Register hex/web/provider **after** this provider: Boot runs
// in registration order and the web provider starts accepting requests in its
// Boot, so it must come last. The site provider resolves "http" and the
// optional "assets" binding during Boot, not Register, so the binding is
// visible whichever provider's Register created it.
//
// Lifecycle hooks: build.before/build.after and page.rendered fire during each
// build (Boot and every Reload); serve.started runs once Boot has mounted the
// routes; site.reloaded runs after a successful reload swapped the snapshot in.
//
// A theme without a "stats" template leaves the /stats route answering 404
// with the themed not-found page (never a 500), and names no stats node in the
// link graph: the page is the theme's to supply, the route is not optional
// per-theme plumbing. The search index stays content-only either way — the
// stats page is a report, not a page in the corpus, so it never gets a search
// document.
//
// The site and renderer live in a swappable snapshot: Reload rebuilds them
// from Source and atomically replaces the pair, and every mounted route and
// MCP tool reads the current snapshot per request. That is how
// `hex gen docs --serve --watch` picks up content edits without dropping
// in-flight responses.
//
// Search: when a hex/search Opener is bound as "search" (register
// search/provider), the site indexes through it — driver selected by config
// (sqlite FTS5 by default). Otherwise the dependency-free memory driver is
// used.
package provider

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/sitecfg"
	"github.com/jordanbrauer/hex/site/theme"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/web"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("site/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Provider builds, binds, and serves a site.
type Provider struct {
	provider.Base

	// Source is the markdown content tree (embed.FS, os.DirFS, …).
	// Required.
	Source fs.FS

	// Theme is the presentation layer: templates (and optionally static
	// assets). Required — the engine ships no theme.
	Theme theme.Theme

	// Assets, when set, is the application's built frontend. It wins over
	// the container's "assets" binding (bound by hex/web/provider) and is
	// served under its prefix, which redirect validation also reserves.
	// Theme assets are always unioned underneath, so a project file overrides
	// a same-named theme file. Leave nil to use the binding when one is
	// bound, or the theme's own assets alone when neither exists.
	Assets *asset.Assets

	// AssetPrefix is the fallback URL prefix when no asset set supplies one
	// (no Assets field, no bound "assets" binding, and no theme assets). The
	// resolved asset set's Prefix() always wins over it, and an empty value
	// falls back to asset.DefaultPrefix ("/assets/"). The resolved prefix
	// feeds templates, the mounted asset route, and redirect validation.
	AssetPrefix string

	// Binding is the container name for the *site.Site. Defaults to
	// "site". The binding resolves per call and follows a Reload, but a
	// resolution before Bootstrap completes has no site to return and
	// fails — Register defers the first build so app providers registered
	// later can add Go hooks before it. A Reload retires the previous
	// Site (closing its search index once in-flight requests finish), so
	// consumers that keep a Site across reloads must resolve again.
	Binding string

	// HTTPBinding is the container name of the *web.Server to mount on.
	// Defaults to "http".
	HTTPBinding string

	// Namespace is the config namespace read for site settings.
	// Defaults to "site".
	Namespace string

	// Redirects declares permanent redirects in code, alongside the site
	// config namespace's [[redirects]] declarations and the per-entry
	// redirect_from frontmatter. Sources and targets are route paths; a
	// target must resolve to a published entry or a configured section. Use
	// it for a redirect the app derives at runtime, or one that points at a
	// section landing page.
	Redirects []site.Redirect

	// Profile, when set, makes the provider resolve a fresh standalone docs
	// profile on Boot and every Reload instead of using the app's Source,
	// Theme, config namespace and asset wiring. hex/site/preview uses it to
	// boot the same docs-profile construction path static export uses, with
	// content, site.toml markdown/search overrides, theme, assets, hooks and
	// Lua scripts resolving through one builder. The provider still mounts
	// the same routes, MCP tools and error handling.
	Profile func(context.Context) (*sitecfg.Profile, error)

	mu         sync.RWMutex
	current    *snapshot
	registry   *hooks.Registry
	siteOpts   site.Options
	renderOpts render.Options
	assets     *asset.Assets
	apiSpec    string
	app        provider.Application
}

// snapshot is one immutable build of the site plus its renderer. A reload
// replaces the whole snapshot, so requests that acquired the previous one
// keep rendering it until they finish.
type snapshot struct {
	site     *site.Site
	renderer *render.Renderer
	assets   *asset.Assets
	profile  *sitecfg.Profile
}

// siteConfig mirrors the site config namespace. Identity fields sit at the
// top level beside the structural sections so the config reads
// site.title, not site.site.title.
type siteConfig struct {
	Title       string `mapstructure:"title"`
	Description string `mapstructure:"description"`
	GitHubURL   string `mapstructure:"github_url"`

	Sections []struct {
		Name   string `mapstructure:"name"`
		Prefix string `mapstructure:"prefix"`
		Title  string `mapstructure:"title"`
	} `mapstructure:"sections"`

	Redirects []struct {
		From string `mapstructure:"from"`
		To   string `mapstructure:"to"`
	} `mapstructure:"redirects"`

	API struct {
		Spec string `mapstructure:"spec"`
	} `mapstructure:"api"`

	Markdown struct {
		GFM            bool `mapstructure:"gfm"`
		Footnotes      bool `mapstructure:"footnotes"`
		DefinitionList bool `mapstructure:"definition_list"`
		Typographer    bool `mapstructure:"typographer"`
		Linkify        bool `mapstructure:"linkify"`
		Highlight      bool `mapstructure:"highlight"`
		Unsafe         bool `mapstructure:"unsafe"`
	} `mapstructure:"markdown"`

	Search struct {
		IndexBudget int `mapstructure:"index_budget"`
	} `mapstructure:"search"`
}

// Register builds the site and renderer, then binds them.
func (p *Provider) Register(app provider.Application) error {
	if p.Profile != nil {
		return p.registerProfile(app)
	}

	if p.Source == nil {
		return errors.New("site/provider: Source is required (supply your content FS)")
	}

	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("site/provider: resolve config: %w", err)
	}

	ns := p.Namespace
	if ns == "" {
		ns = "site"
	}

	var wc siteConfig
	if err := store.Unmarshal(ns, &wc); err != nil {
		return fmt.Errorf("site/provider: decode namespace %q: %w", ns, err)
	}

	redirects := make([]site.Redirect, 0, len(wc.Redirects)+len(p.Redirects))
	for _, r := range wc.Redirects {
		redirects = append(redirects, site.Redirect{From: r.From, To: r.To})
	}

	redirects = append(redirects, p.Redirects...)

	opts := site.Options{
		Source: p.Source,
		Mark: view.Markdown{
			GFM:            wc.Markdown.GFM,
			Footnotes:      wc.Markdown.Footnotes,
			DefinitionList: wc.Markdown.DefinitionList,
			Typographer:    wc.Markdown.Typographer,
			Linkify:        wc.Markdown.Linkify,
			Highlight:      wc.Markdown.Highlight,
			Unsafe:         wc.Markdown.Unsafe,
		},
		Info: site.SiteInfo{
			Title:       wc.Title,
			Description: wc.Description,
			GitHubURL:   wc.GitHubURL,
		},
		Redirects: redirects,
	}

	for _, s := range wc.Sections {
		opts.Sections = append(opts.Sections, site.Section{Name: s.Name, Prefix: s.Prefix, Title: s.Title})
	}

	// Soft dependency: a bound search opener (driver chosen by its own
	// config) wins; otherwise the site falls back to the memory driver.
	if opener, err := container.Make[search.Opener](app, "search"); err == nil {
		opts.Search = opener
	}

	// The build pipeline's hook registry. App providers registered after
	// this one resolve it in their own Register and add Go filters/actions
	// before Boot; Boot freezes it, so the first build only ever sees the
	// hooks that existed when serving started.
	registry := hooks.New()
	opts.Hooks = registry

	app.Singleton("site.hooks", func(*container.Container) (any, error) {
		return registry, nil
	})

	th := p.Theme
	if th == nil {
		return errors.New("site/provider: Theme is required (supply your theme directory)")
	}

	renderOpts := render.Options{
		Theme:       th,
		IndexBudget: wc.Search.IndexBudget,
	}

	p.registry = registry
	p.siteOpts = opts
	p.renderOpts = renderOpts
	p.apiSpec = wc.API.Spec

	p.bindSite(app)

	return nil
}

// bindSite binds the site and renderer factories under the provider's
// configured binding names. Both app and profile boots expose the same
// contract.
func (p *Provider) bindSite(app provider.Application) {
	binding := p.Binding
	if binding == "" {
		binding = "site"
	}

	app.Bind(binding, func(*container.Container) (any, error) {
		built := p.Site()
		if built == nil {
			return nil, fmt.Errorf("site/provider: %q resolves after Bootstrap (the site is not built yet)", binding)
		}

		return built, nil
	})

	app.Bind(binding+".renderer", func(*container.Container) (any, error) {
		snap, release, err := p.acquire()
		if err != nil {
			return nil, err
		}
		defer release()

		return snap.renderer, nil
	})
}

// registerProfile wires the provider's bindings for a profile-backed boot.
// The hook registry is resolved from the latest built profile, and the site
// and renderer bindings mirror the app-kernel bindings so callers see one
// contract.
func (p *Provider) registerProfile(app provider.Application) error {
	p.app = app
	p.registry = hooks.New()

	app.Bind("site.hooks", func(*container.Container) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()

		return p.registry, nil
	})

	p.bindSite(app)

	return nil
}

// newSnapshot builds a site and renderer from the provider's registered
// options. It takes no lock: the caller publishes the result.
func (p *Provider) newSnapshot(ctx context.Context) (*snapshot, error) {
	opts := p.siteOpts

	api, err := sitecfg.ResolveAPISpec(p.Source, "", p.apiSpec)
	if err != nil {
		return nil, fmt.Errorf("site/provider: %w", err)
	}

	opts.API = api

	built, err := site.Build(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("build site: %w", err)
	}

	renderer, err := render.New(built, p.renderOpts)
	if err != nil {
		_ = built.Close()

		return nil, err
	}

	return &snapshot{site: built, renderer: renderer, assets: p.assets}, nil
}

// newProfileSnapshot freezes the profile's hook registry and builds the site
// and renderer from its resolved config, theme, assets, hooks and Markdown
// extensions. It takes no lock: the caller publishes the result.
func (p *Provider) newProfileSnapshot(ctx context.Context, prof *sitecfg.Profile) (*snapshot, error) {
	if prof.Hooks == nil {
		prof.Hooks = hooks.New()
	}

	prof.Hooks.Freeze()

	opts := prof.SiteOptions()

	// Soft dependency: reuse the app kernel's bound search opener when one
	// exists, matching the app-kernel provider path.
	if p.app != nil {
		if opener, err := container.Make[search.Opener](p.app, "search"); err == nil {
			opts.Search = opener
		}
	}

	built, err := site.Build(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("build site: %w", err)
	}

	renderer, err := render.New(built, prof.RenderOptions(false))
	if err != nil {
		_ = built.Close()

		return nil, err
	}

	return &snapshot{site: built, renderer: renderer, assets: prof.Assets, profile: prof}, nil
}

// Reload rebuilds the site and renderer from the provider's source tree and
// atomically swaps them in. On error the previous snapshot stays active and
// keeps serving; callers (the site/preview content watcher) log the error and
// retry on the next change. A successful swap runs the site.reloaded action
// against the new snapshot.
//
// The registry froze at Boot, so a reload rebuilds through exactly the hooks
// serving started with.
//
// The retired site's search index is closed only after requests that
// acquired the old snapshot have released it, so in-flight responses keep
// working.
func (p *Provider) Reload(ctx context.Context) error {
	if p.Profile != nil {
		return p.reloadProfile(ctx)
	}

	next, err := p.newSnapshot(ctx)
	if err != nil {
		return fmt.Errorf("site/provider: reload: %w", err)
	}

	p.mu.Lock()
	prev := p.current
	p.current = next
	p.mu.Unlock()

	if prev != nil {
		if prev.renderer != nil {
			_ = prev.renderer.Close()
		}

		_ = prev.site.Close()
	}

	if p.registry.HasActions(hooks.SiteReloaded) {
		hooks.Perform(p.registry, hooks.SiteReloaded, next.site.HookContext())
	}

	return nil
}

// reloadProfile resolves a fresh docs profile and swaps the rebuilt site,
// renderer and asset set in atomically. On error the previous snapshot stays
// active; scripts, site.toml, theme and content edits all go through the same
// profile builder as static export.
func (p *Provider) reloadProfile(ctx context.Context) error {
	prof, err := p.Profile(ctx)
	if err != nil {
		return fmt.Errorf("site/provider: reload: %w", err)
	}

	next, err := p.newProfileSnapshot(ctx, prof)
	if err != nil {
		_ = prof.Close()

		return fmt.Errorf("site/provider: reload: %w", err)
	}

	p.mu.Lock()
	prev := p.current
	p.current = next
	p.registry = prof.Hooks
	p.assets = prof.Assets
	p.mu.Unlock()

	if prev != nil {
		if prev.renderer != nil {
			_ = prev.renderer.Close()
		}

		_ = prev.site.Close()

		if prev.profile != nil && prev.profile != prof {
			_ = prev.profile.Close()
		}
	}

	if prof.Hooks.HasActions(hooks.SiteReloaded) {
		hooks.Perform(prof.Hooks, hooks.SiteReloaded, next.site.HookContext())
	}

	return nil
}

// acquire returns the active snapshot. The caller must call release when
// done; the read lock it holds defers a reload's swap (and the old site's
// Close) until the response has finished.
func (p *Provider) acquire() (*snapshot, func(), error) {
	p.mu.RLock()

	if p.current == nil {
		p.mu.RUnlock()

		return nil, nil, errors.New("site/provider: site is not built")
	}

	return p.current, p.mu.RUnlock, nil
}

// assetsBinding is the shared container key hex/web/provider binds a built
// frontend under. Its absence is not an error.
const assetsBinding = "assets"

// resolveAssets picks the asset set and prefix to serve, in precedence order:
// the explicit Assets field, the shared "assets" binding, the theme's own
// files as fallback; a project frontend overrides a same-named theme file.
// The resolved set's prefix wins over AssetPrefix, which wins over
// asset.DefaultPrefix. A nil set means the site has no assets at all and
// mounts no asset route.
func (p *Provider) resolveAssets(app provider.Application) (*asset.Assets, string, error) {
	primary := p.Assets

	if primary == nil {
		// Soft dependency: web/provider binds the app's built frontend. A
		// missing binding simply means the app has none; a malformed or
		// failing factory degrades the same way, matching the search and
		// site.blocks soft dependencies.
		if bound, err := container.Make[*asset.Assets](app, assetsBinding); err == nil {
			primary = bound
		}
	}

	// The explicit set may already carry theme files (sitecfg.LoadAssets
	// builds it that way); layering the theme again is harmless and keeps the
	// provider correct for a bare frontend set.
	return sitecfg.ResolveAssets(p.Theme, primary, "", p.AssetPrefix)
}

// Boot freezes the hook registry, resolves the asset set, builds the first
// site and renderer, mounts the site's routes, and runs the serve.started
// action. Building here — rather than in Register — is what lets app providers
// registered after site/provider add Go filters before the first build sees
// them; the freeze makes the set immutable once serving starts.
func (p *Provider) Boot(ctx context.Context, app provider.Application) error {
	if p.Profile != nil {
		return p.bootProfile(ctx, app)
	}

	if p.registry == nil {
		p.registry = hooks.New()
	}

	p.registry.Freeze()

	// Soft dependency, resolved here rather than in Register: a bound Lua
	// block registry (site/lua/provider) extends the markdown pipeline with
	// :::block dispatch. site/lua/provider registers after this provider
	// (its scripts need "site.hooks"), and every Register runs before any
	// Boot, so the binding exists by now.
	if blocks, err := container.Make[*lua.Blocks](app, "site.blocks"); err == nil {
		p.siteOpts.Extensions = append(p.siteOpts.Extensions, blocks.Extension())
	}

	assets, prefix, err := p.resolveAssets(app)
	if err != nil {
		return fmt.Errorf("site/provider: %w", err)
	}

	p.assets = assets
	p.siteOpts.AssetPrefix = prefix
	p.renderOpts.Asset = asset.URLFunc(assets, prefix)
	p.renderOpts.AssetPrefix = prefix

	snap, err := p.newSnapshot(ctx)
	if err != nil {
		return fmt.Errorf("site/provider: %w", err)
	}

	p.mu.Lock()
	p.current = snap
	p.mu.Unlock()

	if err := p.serveBoot(ctx, app, snap, p.registry); err != nil {
		_ = p.discardSnapshot()
		return err
	}

	return nil
}

// bootProfile resolves the standalone docs profile, freezes its hook registry,
// builds the first snapshot and mounts the site routes.
func (p *Provider) bootProfile(ctx context.Context, app provider.Application) error {
	p.app = app

	prof, err := p.Profile(ctx)
	if err != nil {
		return fmt.Errorf("site/provider: resolve docs profile: %w", err)
	}

	snap, err := p.newProfileSnapshot(ctx, prof)
	if err != nil {
		_ = prof.Close()

		return err
	}

	p.mu.Lock()
	p.current = snap
	p.registry = prof.Hooks
	p.assets = prof.Assets
	p.mu.Unlock()

	if err := p.serveBoot(ctx, app, snap, prof.Hooks); err != nil {
		_ = p.discardSnapshot()
		_ = prof.Close()
		return err
	}

	return nil
}

// discardSnapshot closes and clears the active snapshot after a failed Boot,
// when the registry never records the provider as booted and will not call
// Shutdown.
func (p *Provider) discardSnapshot() error {
	p.mu.Lock()
	snap := p.current
	p.current = nil
	p.mu.Unlock()

	if snap == nil {
		return nil
	}

	var errs []error

	if snap.renderer != nil {
		errs = append(errs, snap.renderer.Close())
	}

	if snap.site != nil {
		errs = append(errs, snap.site.Close())
	}

	return errors.Join(errs...)
}

// serveBoot mounts the site's routes and MCP tools on the kernel, installs
// the themed error handler, and runs the serve.started action.
func (p *Provider) serveBoot(ctx context.Context, app provider.Application, snap *snapshot, registry *hooks.Registry) error {
	httpBinding := p.HTTPBinding
	if httpBinding == "" {
		httpBinding = "http"
	}

	srv, err := container.Make[*web.Server](app, httpBinding)
	if err != nil {
		return fmt.Errorf("site/provider: resolve %q (register web/provider first): %w", httpBinding, err)
	}

	p.mount(srv)

	if err := p.installErrorHandler(srv); err != nil {
		return err
	}

	p.registerMCPTools(app)

	if registry.HasActions(hooks.ServeStarted) {
		hooks.Perform(registry, hooks.ServeStarted, snap.site.HookContext())
	}

	return nil
}

// serverErrorPage is the theme template name 5xx responses render.
const serverErrorPage = "500"

// installErrorHandler routes 5xx errors through the theme's "500" page.
//
// hex/web's Recover middleware hands a recovered panic to echo's error handler
// as a plain error, so returned errors and panics land here alike. The status
// comes from echo.StatusCode (500 otherwise), the page renders from the
// current snapshot (so a Reload is honoured), and the response commits with
// text/html; charset=utf-8 and Cache-Control: no-cache. Non-5xx errors, and
// any failure to render, defer to the handler installed before this one.
//
// A theme without a "500" page leaves the server's error handling exactly as
// it was: no themed page, and no boot error.
func (p *Provider) installErrorHandler(srv *web.Server) error {
	snap, release, err := p.acquire()
	if err != nil {
		return err
	}

	hasPage := snap.renderer.HasPage(serverErrorPage)
	release()

	if !hasPage {
		return nil
	}

	e := srv.Echo()
	fallback := e.HTTPErrorHandler

	e.HTTPErrorHandler = func(c *echo.Context, reqErr error) {
		if res, err := echo.UnwrapResponse(c.Response()); err == nil && res.Committed {
			return
		}

		status := echo.StatusCode(reqErr)
		if status == 0 {
			status = http.StatusInternalServerError
		}

		if status < http.StatusInternalServerError {
			fallback(c, reqErr)

			return
		}

		snap, release, acquireErr := p.acquire()
		if acquireErr != nil {
			fallback(c, reqErr)

			return
		}
		defer release()

		// Render before committing anything: a theme error still gets the
		// server's own error handling instead of a half-written page.
		var body bytes.Buffer

		if renderErr := snap.renderer.ServerError(&body, status); renderErr != nil {
			fallback(c, reqErr)

			return
		}

		header := c.Response().Header()
		header.Set(echo.HeaderContentType, echo.MIMETextHTMLCharsetUTF8)
		header.Set(echo.HeaderCacheControl, "no-cache")

		c.Response().WriteHeader(status)

		if c.Request().Method == http.MethodHead {
			return
		}

		if _, writeErr := c.Response().Write(body.Bytes()); writeErr != nil {
			e.Logger.Error("site/provider: write error response", "error", writeErr)
		}
	}

	return nil
}

// registerMCPTools registers read-only discovery tools on the "mcp"
// binding when one is present (register mcp/provider first). Transport and
// mounting stay with hex/mcp; this is tool definitions only.
func (p *Provider) registerMCPTools(app provider.Application) {
	srv, err := container.Make[*mcp.Server](app, "mcp")
	if err != nil || srv == nil {
		return
	}

	mcp.AddTool(srv, "search_wiki",
		"Fulltext search across the documentation site. Returns matching pages with snippets.",
		func(ctx context.Context, in struct {
			Query string `json:"query" jsonschema:"required" jsonschema_description:"search terms"`
			Limit int    `json:"limit" jsonschema_description:"max results (default 10)"`
		}) (string, error) {
			snap, release, err := p.acquire()
			if err != nil {
				return "", err
			}
			defer release()

			hits, err := snap.site.Search(ctx, in.Query, in.Limit)
			if err != nil {
				return "", err
			}

			return encodeJSON(hits)
		})

	mcp.AddTool(srv, "get_entry",
		"Fetch one documentation page by slug: title, summary, plaintext, tags, and outgoing links.",
		func(ctx context.Context, in struct {
			Slug string `json:"slug" jsonschema:"required" jsonschema_description:"page slug, e.g. /guides/getting-started"`
		}) (string, error) {
			snap, release, err := p.acquire()
			if err != nil {
				return "", err
			}
			defer release()

			e := snap.site.Entry(in.Slug)
			if e == nil {
				return "", fmt.Errorf("no entry at %q", in.Slug)
			}

			return encodeJSON(map[string]any{
				"slug":      e.Slug,
				"title":     e.Title,
				"summary":   e.Summary,
				"text":      e.Text,
				"tags":      e.Meta.Tags,
				"outgoing":  e.Outgoing,
				"backlinks": len(e.Backlinks),
				"toc":       e.TOC,
			})
		})

	mcp.AddTool(srv, "list_sections",
		"List the site's sections with their entry counts.",
		func(ctx context.Context, in struct{}) (string, error) {
			type sectionInfo struct {
				Name    string `json:"name"`
				Prefix  string `json:"prefix"`
				Title   string `json:"title"`
				Entries int    `json:"entries"`
			}

			out := []sectionInfo{}

			snap, release, err := p.acquire()
			if err != nil {
				return "", err
			}
			defer release()

			for _, sec := range snap.site.Sections() {
				out = append(out, sectionInfo{
					Name: sec.Name, Prefix: sec.Prefix, Title: sec.Title,
					Entries: len(snap.site.EntriesInSection(sec.Name)),
				})
			}

			return encodeJSON(out)
		})

	mcp.AddTool(srv, "list_tags",
		"List every tag with how many pages carry it.",
		func(ctx context.Context, in struct{}) (string, error) {
			snap, release, err := p.acquire()
			if err != nil {
				return "", err
			}
			defer release()

			return encodeJSON(snap.site.Tags())
		})
}

// encodeJSON renders a tool result as compact JSON.
func encodeJSON(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("site/provider: encode tool result: %w", err)
	}

	return string(data), nil
}

// Shutdown closes the current site's search index.
func (p *Provider) Shutdown(ctx context.Context, app provider.Application) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.current == nil {
		return nil
	}

	built := p.current.site
	renderer := p.current.renderer
	prof := p.current.profile
	p.current = nil

	if renderer != nil {
		_ = renderer.Close()
	}

	if prof != nil {
		_ = prof.Close()
	}

	return built.Close()
}

// Site returns the currently served site (tests, advanced wiring). It is nil
// until Boot has built the first snapshot. It moves with a Reload; a
// previously returned Site is retired (its search index closed) once the
// requests holding it finish, so do not cache it across reloads.
func (p *Provider) Site() *site.Site {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.current == nil {
		return nil
	}

	return p.current.site
}

// mount registers all site routes on the server. Every handler resolves the
// current snapshot per request (see acquire), so a Reload swaps what the
// routes serve without re-mounting them.
func (p *Provider) mount(srv *web.Server) {
	e := srv.Echo()

	html := p.htmlHandler()

	e.GET("/", html(func(s *snapshot, c *echo.Context) error { return s.renderer.Index(c.Response()) }))
	e.GET("/search", html(searchHandler))
	e.GET("/tags", html(func(s *snapshot, c *echo.Context) error { return s.renderer.Tags(c.Response()) }))
	e.GET("/tag/:slug", html(func(s *snapshot, c *echo.Context) error {
		slug := c.Param("slug")

		return s.renderer.Tag(c.Response(), site.Tag{Display: humanize(slug), Slug: slug})
	}))
	e.GET("/lexicon", html(func(s *snapshot, c *echo.Context) error { return s.renderer.Lexicon(c.Response()) }))

	// The provider-owned stats page. A theme without the template gets the
	// themed not-found page (the route still exists), never a render error.
	e.GET(render.StatsSlug, html(statsHandler))

	// The optional API docs page and its local OpenAPI spec artifact. Both
	// routes are always mounted and guard against the live snapshot so a
	// reload can toggle [api] config without remounting.
	e.GET(render.APISlug, html(apiHandler))
	e.GET(render.APISlug+"/:file", p.snapshotHandler(apiSpecHandler))

	p.mountJSONRoutes(e)

	if p.Profile != nil {
		e.Use(p.snapshotAssetMiddleware())
	} else if p.assets != nil {
		e.GET(p.assets.Prefix()+"*", echo.WrapHandler(p.assets.Handler()))
		e.HEAD(p.assets.Prefix()+"*", echo.WrapHandler(p.assets.Handler()))
	}

	// Entries and section landing pages share the catch-all: sections must
	// resolve against the live snapshot, not the boot-time list, so an edit
	// lands without a restart. Exact routes above win over the wildcard.
	e.GET("/*", html(catchAllHandler))
}

// snapshotAssetMiddleware serves the current snapshot's asset set, so a
// profile reload that changes theme assets, the project frontend, or the
// configured asset prefix swaps the asset route along with the pages. Only
// GET and HEAD under the active prefix are intercepted; everything else falls
// through to the site's routes.
func (p *Provider) snapshotAssetMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			if req.Method != http.MethodGet && req.Method != http.MethodHead {
				return next(c)
			}

			snap, release, err := p.acquire()
			if err != nil {
				return next(c)
			}
			defer release()

			if snap.assets == nil || !strings.HasPrefix(req.URL.Path, snap.assets.Prefix()) {
				return next(c)
			}

			snap.assets.Handler().ServeHTTP(c.Response(), req)

			return nil
		}
	}
}

// htmlHandler wraps a snapshot-scoped handler with the per-request acquire /
// release and the no-cache HTML headers every page shares.
func (p *Provider) htmlHandler() func(func(*snapshot, *echo.Context) error) echo.HandlerFunc {
	return func(fn func(*snapshot, *echo.Context) error) echo.HandlerFunc {
		return func(c *echo.Context) error {
			snap, release, err := p.acquire()
			if err != nil {
				return err
			}
			defer release()

			c.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
			c.Response().Header().Set("Cache-Control", "no-cache")

			return fn(snap, c)
		}
	}
}

// searchHandler renders the search page, or just the results fragment for
// htmx requests.
func searchHandler(s *snapshot, c *echo.Context) error {
	query := c.QueryParam("q")

	hits, err := s.site.Search(c.Request().Context(), query, 25)
	if err != nil {
		return err
	}

	if c.Request().Header.Get("HX-Request") != "" {
		return s.renderer.SearchFragment(c.Response(), query, hits)
	}

	return s.renderer.Search(c.Response(), query, hits)
}

// statsHandler renders the provider-owned stats page, falling back to the
// themed not-found page when the theme has no stats template.
func statsHandler(s *snapshot, c *echo.Context) error {
	if !s.renderer.HasPage(render.StatsPage) {
		c.Response().WriteHeader(http.StatusNotFound)

		return s.renderer.NotFound(c.Response())
	}

	return s.renderer.Stats(c.Response())
}

// apiHandler renders the optional API docs page, falling back to the themed
// not-found page when [api] spec is unset or the theme has no api template.
func apiHandler(s *snapshot, c *echo.Context) error {
	if !s.site.API().Enabled() || !s.renderer.HasPage(render.APIPage) {
		c.Response().WriteHeader(http.StatusNotFound)

		return s.renderer.NotFound(c.Response())
	}

	return s.renderer.API(c.Response())
}

// apiSpecHandler serves the configured local OpenAPI document at its artifact
// path. Any other /api/<file> request falls through to entry routing so an
// entry slug under /api remains reachable.
func apiSpecHandler(s *snapshot, c *echo.Context) error {
	api := s.site.API()
	if !api.Enabled() || !s.renderer.HasPage(render.APIPage) || len(api.Spec) == 0 || api.SpecName == "" || c.Param("file") != api.SpecName {
		// Fall through to page routing with the same HTML response headers
		// htmlHandler sets, since this route is not wrapped by it.
		header := c.Response().Header()
		header.Set("Content-Type", "text/html; charset=utf-8")
		header.Set("Cache-Control", "no-cache")

		return serveSlug(s, c, render.APISlug+"/"+c.Param("file"))
	}

	c.Response().Header().Set("Cache-Control", "no-cache")

	return c.Blob(http.StatusOK, apiSpecContentType(api.SpecName), api.Spec)
}

// apiSpecContentType returns the media type for a local spec artifact.
func apiSpecContentType(name string) string {
	if strings.HasSuffix(strings.ToLower(name), ".yaml") {
		return "application/yaml"
	}

	return "application/json"
}

// snapshotHandler wraps a snapshot-scoped handler without adding response
// headers, for non-HTML routes that resolve the live snapshot per request.
func (p *Provider) snapshotHandler(fn func(*snapshot, *echo.Context) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		snap, release, err := p.acquire()
		if err != nil {
			return err
		}
		defer release()

		return fn(snap, c)
	}
}

// catchAllHandler resolves entry and section landing pages against the live
// snapshot, so an edit lands without a restart. A retired URL declared through
// an entry's redirect_from frontmatter answers with a permanent redirect once
// no page or section owns it.
func catchAllHandler(s *snapshot, c *echo.Context) error {
	return serveSlug(s, c, "/"+strings.TrimPrefix(c.Param("*"), "/"))
}

// serveSlug renders the entry, section landing page, redirect, or themed 404
// that owns slug against the live snapshot.
func serveSlug(s *snapshot, c *echo.Context, slug string) error {
	if entry := s.site.Entry(slug); entry != nil {
		c.Response().WriteHeader(http.StatusOK)

		return s.renderer.Entry(c.Response(), entry)
	}

	if sec, ok := sectionByPrefix(s.site.Sections(), slug); ok {
		c.Response().WriteHeader(http.StatusOK)

		return s.renderer.Section(c.Response(), sec)
	}

	if redirect, ok := s.site.Redirect(slug); ok {
		return permanentRedirect(c, redirect)
	}

	c.Response().WriteHeader(http.StatusNotFound)

	return s.renderer.NotFound(c.Response())
}

// permanentRedirect answers a retired route with a 301 to the page that
// replaced it. 301 is the documented choice: documentation pages are GET-only,
// so method preservation (308) buys nothing and 301 is the most widely cached
// and understood permanent redirect. The request's query string carries over,
// so deep links to a moved page keep their parameters.
func permanentRedirect(c *echo.Context, r site.Redirect) error {
	target := r.To

	if query := c.Request().URL.RawQuery; query != "" {
		target += "?" + query
	}

	return c.Redirect(http.StatusMovedPermanently, target)
}

// mountJSONRoutes mounts the no-cache JSON endpoints. Both read the live
// snapshot so a reload swaps the payload without re-mounting.
func (p *Provider) mountJSONRoutes(e *echo.Echo) {
	// The search index the client-side search page loads.
	p.serveJSON(e, "/search-index.json", func(s *snapshot) ([]byte, error) {
		return s.renderer.SearchIndexJSON()
	})

	// The link graph: the same payload `hex gen docs` writes as
	// graph.json, from the same encoder (render.Renderer.GraphJSON, which
	// adds the provider-owned stats route when the theme renders it).
	p.serveJSON(e, "/api/graph", func(s *snapshot) ([]byte, error) {
		return s.renderer.GraphJSON()
	})
}

// serveJSON mounts a no-cache JSON endpoint whose body is encoded from the
// live snapshot.
func (p *Provider) serveJSON(e *echo.Echo, route string, encode func(*snapshot) ([]byte, error)) {
	e.GET(route, func(c *echo.Context) error {
		snap, release, err := p.acquire()
		if err != nil {
			return err
		}
		defer release()

		body, err := encode(snap)
		if err != nil {
			return err
		}

		c.Response().Header().Set("Cache-Control", "no-cache")

		return c.Blob(http.StatusOK, "application/json", body)
	})
}

// sectionByPrefix resolves a section landing path ("/guides/") against the
// configured sections. The root fallback ("/") itself has no landing page.
func sectionByPrefix(sections []site.Section, slug string) (site.Section, bool) {
	for _, sec := range sections {
		if sec.Prefix != "" && sec.Prefix != "/" && sec.Prefix == slug {
			return sec, true
		}
	}

	return site.Section{}, false
}

// humanize turns a slug into a display label.
func humanize(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "-", " ")

	if s == "" {
		return s
	}

	r := []rune(s)
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]

	return string(r)
}
