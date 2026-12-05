// Package provider is the default hex/wiki service provider.
//
// Register builds a wiki.Site from the consumer-supplied content FS and the
// "wiki" config namespace, builds the theme renderer, and binds both into the
// container ("wiki" for the *wiki.Site, "wiki.renderer" for the
// *render.Renderer). Boot mounts the rendered routes, the search index, and
// theme assets on the hex/web server ("http"). Shutdown closes the site's
// search index.
//
// Search: when a hex/search Opener is bound as "search" (register
// search/provider), the site indexes through it — driver selected by config
// (sqlite FTS5 by default). Otherwise the dependency-free memory driver is
// used.
package provider

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/wiki"
	"github.com/jordanbrauer/hex/wiki/render"
	"github.com/jordanbrauer/hex/wiki/theme"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("wiki/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Provider builds, binds, and serves a wiki site.
type Provider struct {
	provider.Base

	// Source is the markdown content tree (embed.FS, os.DirFS, …).
	// Required.
	Source fs.FS

	// Theme is the presentation layer; nil uses theme.Default().
	Theme theme.Theme

	// Dev disables asset hashing and serves no-cache (OPEN-8).
	Dev bool

	// Binding is the container name for the *wiki.Site. Defaults to
	// "wiki".
	Binding string

	// HTTPBinding is the container name of the *web.Server to mount on.
	// Defaults to "http".
	HTTPBinding string

	// Namespace is the config namespace read for site settings.
	// Defaults to "wiki".
	Namespace string

	site     *wiki.Site
	renderer *render.Renderer
}

// wikiConfig mirrors the wiki config namespace.
type wikiConfig struct {
	Site struct {
		Title       string `mapstructure:"title"`
		Description string `mapstructure:"description"`
		GitHubURL   string `mapstructure:"github_url"`
	} `mapstructure:"site"`

	Sections []struct {
		Name   string `mapstructure:"name"`
		Prefix string `mapstructure:"prefix"`
		Title  string `mapstructure:"title"`
	} `mapstructure:"sections"`

	Theme struct {
		Dev bool `mapstructure:"dev"`
	} `mapstructure:"theme"`
}

// Register builds the site and renderer, then binds them.
func (p *Provider) Register(app provider.Application) error {
	if p.Source == nil {
		return errors.New("wiki/provider: Source is required (supply your content FS)")
	}

	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("wiki/provider: resolve config: %w", err)
	}

	ns := p.Namespace
	if ns == "" {
		ns = "wiki"
	}

	var wc wikiConfig
	if err := store.Unmarshal(ns, &wc); err != nil {
		return fmt.Errorf("wiki/provider: decode namespace %q: %w", ns, err)
	}

	opts := wiki.Options{
		Source: p.Source,
		Info: wiki.SiteInfo{
			Title:       wc.Site.Title,
			Description: wc.Site.Description,
			GitHubURL:   wc.Site.GitHubURL,
		},
	}

	for _, s := range wc.Sections {
		opts.Sections = append(opts.Sections, wiki.Section{Name: s.Name, Prefix: s.Prefix, Title: s.Title})
	}

	// Soft dependency: a bound search opener (driver chosen by its own
	// config) wins; otherwise wiki falls back to the memory driver.
	if opener, err := container.Make[search.Opener](app, "search"); err == nil {
		opts.Search = opener
	}

	site, err := wiki.Build(context.Background(), opts)
	if err != nil {
		return fmt.Errorf("wiki/provider: build site: %w", err)
	}

	th := p.Theme
	if th == nil {
		th = theme.Default()
	}

	renderer, err := render.New(site, render.Options{Theme: th, Dev: p.Dev || wc.Theme.Dev})
	if err != nil {
		_ = site.Close()

		return fmt.Errorf("wiki/provider: %w", err)
	}

	p.site = site
	p.renderer = renderer

	binding := p.Binding
	if binding == "" {
		binding = "wiki"
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.site, nil
	})

	app.Singleton(binding+".renderer", func(*container.Container) (any, error) {
		return p.renderer, nil
	})

	return nil
}

// Boot mounts the site's routes, search index, and assets on hex/web.
func (p *Provider) Boot(ctx context.Context, app provider.Application) error {
	httpBinding := p.HTTPBinding
	if httpBinding == "" {
		httpBinding = "http"
	}

	srv, err := container.Make[*web.Server](app, httpBinding)
	if err != nil {
		return fmt.Errorf("wiki/provider: resolve %q (register web/provider first): %w", httpBinding, err)
	}

	p.mount(srv)

	return nil
}

// Shutdown closes the site's search index.
func (p *Provider) Shutdown(ctx context.Context, app provider.Application) error {
	if p.site == nil {
		return nil
	}

	return p.site.Close()
}

// Site returns the built site (tests, advanced wiring).
func (p *Provider) Site() *wiki.Site { return p.site }

// mount registers all wiki routes on the server.
func (p *Provider) mount(srv *web.Server) {
	e := srv.Echo()
	r := p.renderer

	html := func(fn func(c echo.Context) error) echo.HandlerFunc {
		return func(c echo.Context) error {
			c.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
			c.Response().Header().Set("Cache-Control", "no-cache")

			return fn(c)
		}
	}

	e.GET("/", html(func(c echo.Context) error { return r.Index(c.Response()) }))
	e.GET("/search", html(func(c echo.Context) error {
		query := c.QueryParam("q")

		hits, err := p.site.Search(c.Request().Context(), query, 25)
		if err != nil {
			return err
		}

		return r.Search(c.Response(), query, hits)
	}))

	e.GET("/tags", html(func(c echo.Context) error { return r.Tags(c.Response()) }))
	e.GET("/tag/:slug", html(func(c echo.Context) error {
		slug := c.Param("slug")

		return r.Tag(c.Response(), wiki.Tag{Display: humanize(slug), Slug: slug})
	}))

	e.GET("/lexicon", html(func(c echo.Context) error { return r.Lexicon(c.Response()) }))

	e.GET("/search-index.json", func(c echo.Context) error {
		body, err := r.SearchIndexJSON()
		if err != nil {
			return err
		}

		c.Response().Header().Set("Cache-Control", "no-cache")

		return c.Blob(http.StatusOK, "application/json", body)
	})

	e.GET("/assets/*", echo.WrapHandler(r.AssetHandler()))
	e.HEAD("/assets/*", echo.WrapHandler(r.AssetHandler()))

	// Section index pages.
	for _, sec := range p.site.Sections() {
		if sec.Prefix == "" {
			continue
		}

		prefix := sec.Prefix
		e.GET(prefix, html(func(c echo.Context) error { return r.Section(c.Response(), sec) }))
	}

	// Entries: catch-all registered last so exact routes win.
	e.GET("/*", html(func(c echo.Context) error {
		slug := "/" + strings.TrimPrefix(c.Param("*"), "/")

		if entry := p.site.Entry(slug); entry != nil {
			c.Response().WriteHeader(http.StatusOK)

			return r.Entry(c.Response(), entry)
		}

		c.Response().WriteHeader(http.StatusNotFound)

		return r.NotFound(c.Response())
	}))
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
