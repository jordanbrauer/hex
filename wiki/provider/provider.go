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
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/content"
	"github.com/jordanbrauer/hex/mcp"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/wiki"
	wikilua "github.com/jordanbrauer/hex/wiki/lua"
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

	// Theme is the presentation layer: templates (and optionally static
	// assets). Required — the engine ships no theme.
	Theme theme.Theme

	// Assets, when set, mounts the application's built frontend under its
	// prefix and feeds asset() resolution in templates.
	Assets *asset.Assets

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
		Mark: content.Markdown{
			GFM:            wc.Markdown.GFM,
			Footnotes:      wc.Markdown.Footnotes,
			DefinitionList: wc.Markdown.DefinitionList,
			Typographer:    wc.Markdown.Typographer,
			Linkify:        wc.Markdown.Linkify,
			Highlight:      wc.Markdown.Highlight,
			Unsafe:         wc.Markdown.Unsafe,
		},
		Info: wiki.SiteInfo{
			Title:       wc.Site.Title,
			Description: wc.Site.Description,
			GitHubURL:   wc.Site.GitHubURL,
		},
	}

	for _, s := range wc.Sections {
		opts.Sections = append(opts.Sections, wiki.Section{Name: s.Name, Prefix: s.Prefix, Title: s.Title})
	}

	// Soft dependency: a bound Lua block registry (wiki/lua/provider)
	// extends the markdown pipeline with :::block dispatch.
	if blocks, err := container.Make[*wikilua.Blocks](app, "wiki.blocks"); err == nil {
		opts.Extensions = append(opts.Extensions, blocks.Extension())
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
		return errors.New("wiki/provider: Theme is required (supply your theme directory)")
	}

	renderOpts := render.Options{
		Theme:       th,
		IndexBudget: wc.Search.IndexBudget,
	}

	if p.Assets != nil {
		renderOpts.Asset = p.Assets.URL
	}

	renderer, err := render.New(site, renderOpts)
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
	p.registerMCPTools(app)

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
			hits, err := p.site.Search(ctx, in.Query, in.Limit)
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
			e := p.site.Entry(in.Slug)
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

			for _, sec := range p.site.Sections() {
				out = append(out, sectionInfo{
					Name: sec.Name, Prefix: sec.Prefix, Title: sec.Title,
					Entries: len(p.site.EntriesInSection(sec.Name)),
				})
			}

			return encodeJSON(out)
		})

	mcp.AddTool(srv, "list_tags",
		"List every tag with how many pages carry it.",
		func(ctx context.Context, in struct{}) (string, error) {
			return encodeJSON(p.site.Tags())
		})
}

// encodeJSON renders a tool result as compact JSON.
func encodeJSON(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("wiki/provider: encode tool result: %w", err)
	}

	return string(data), nil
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

		if c.Request().Header.Get("HX-Request") != "" {
			return r.SearchFragment(c.Response(), query, hits)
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

	if p.Assets != nil {
		e.GET(p.Assets.Prefix()+"*", echo.WrapHandler(p.Assets.Handler()))
		e.HEAD(p.Assets.Prefix()+"*", echo.WrapHandler(p.Assets.Handler()))
	}

	// Section index pages. The root fallback ("/") is the index route
	// itself, so it gets no separate page.
	for _, sec := range p.site.Sections() {
		if sec.Prefix == "" || sec.Prefix == "/" {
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
