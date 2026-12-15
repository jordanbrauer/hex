// Package preview serves a documentation site for development: it boots a
// complete hex application in-process around a markdown content tree and serves
// the rendered site in the foreground, rebuilding it when the content changes.
//
// It is the live half of the site tooling. `hex gen docs --serve` is the
// app-facing entry point, and `hex gen docs --serve --watch` rebuilds on
// content edits; both reuse the same sitecfg layout resolution and
// site/provider snapshot swap as the static artifact, so a project that
// previews correctly also exports correctly. The preview boots the site
// through site/provider's config namespace, forwarding the content tree's
// site.toml redirects; the static exporter additionally applies the content
// tree's site.toml markdown and search overrides.
//
// The kernel is dedicated to the preview: config, search, optional MCP, site,
// and web providers, in that order. The CLI that mounts the command keeps its
// own kernel untouched.
package preview

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/asset"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexlog "github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/mcp"
	mcpprovider "github.com/jordanbrauer/hex/mcp/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	searchprovider "github.com/jordanbrauer/hex/search/provider"
	"github.com/jordanbrauer/hex/site"
	siteprovider "github.com/jordanbrauer/hex/site/provider"
	"github.com/jordanbrauer/hex/site/sitecfg"
	"github.com/jordanbrauer/hex/site/theme"
	webprovider "github.com/jordanbrauer/hex/web/provider"
)

// Options configures Serve.
type Options struct {
	// Dir is the content tree.
	Dir string

	// Addr is the listen address.
	Addr string

	// Title overrides the site title (site.toml's title is the
	// fallback, then the humanized directory name).
	Title string

	// ThemeDir is the theme directory. Defaults through
	// sitecfg.ResolveLayout: site.toml's theme key, then <Dir>/theme, then
	// <Dir>/../theme.
	ThemeDir string

	// AssetsDir, when set, serves a built frontend directory under the
	// asset prefix (overrides same-named theme assets). Defaults through
	// sitecfg.ResolveLayout: site.toml's assets key, then <Dir>/../public,
	// then <Dir>/public.
	AssetsDir string

	// AssetPrefix overrides the URL prefix assets are served under. When
	// empty, the content site.toml's asset_prefix key applies, then the
	// default "/assets/". Redirect validation reserves the resolved prefix.
	AssetPrefix string

	// Dev marks the preview as a development session. The site's assets
	// are always served revalidating (their URLs are not content-hashed
	// yet), so the command layer uses Dev to turn watching on by default.
	Dev bool

	// Watch rebuilds the site when content files change.
	Watch bool

	// MCP exposes the site's read-only MCP tools (search_wiki, get_entry,
	// list_sections, list_tags) by registering mcp/provider in the serve
	// kernel. Off by default: serving a site opens no MCP endpoint unless
	// asked.
	MCP bool
}

// Serve boots the site application described by opts and blocks until ctx is
// cancelled or the process receives SIGINT or SIGTERM, then shuts the kernel
// down.
func Serve(ctx context.Context, opts Options) error {
	in, err := resolveInputs(opts)
	if err != nil {
		return err
	}

	siteProvider := &siteprovider.Provider{
		Source:      in.source,
		Theme:       in.brand,
		Assets:      in.assets,
		AssetPrefix: in.assetPrefix,
		Redirects:   in.redirects,
	}

	kernel, err := boot(ctx, opts, in, siteProvider)
	if err != nil {
		return err
	}

	defer shutdown(kernel)

	sig, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	logServing(opts, in)

	if err := logMCP(kernel, opts); err != nil {
		return err
	}

	if opts.Watch {
		defer startWatcher(sig, opts.Dir, siteProvider)()
	}

	<-sig.Done()
	hexlog.Info("site: shutdown signalled")

	return nil
}

// inputs is the resolved site description the kernel is booted from.
type inputs struct {
	source      fs.FS
	title       string
	sections    []site.Section
	redirects   []site.Redirect
	assetPrefix string
	layout      sitecfg.Layout
	brand       theme.Theme
	assets      *asset.Assets
}

// resolveInputs loads site.toml, sections, theme, assets and layout, and fills
// in the defaults a flagless preview relies on.
func resolveInputs(opts Options) (*inputs, error) {
	dir := opts.Dir

	source := os.DirFS(dir)

	if _, err := fs.Stat(source, "."); err != nil {
		return nil, fmt.Errorf("site preview: content directory %q: %w", dir, err)
	}

	siteFile, err := sitecfg.LoadSiteFile(dir)
	if err != nil {
		return nil, fmt.Errorf("site preview: %w", err)
	}

	title := opts.Title
	if title == "" && siteFile != nil {
		title = siteFile.Title
	}

	if title == "" {
		title = sitecfg.Humanize(filepath.Base(filepath.Clean(dir)))
	}

	sections, err := sitecfg.ResolveSections(siteFile, source)
	if err != nil {
		return nil, fmt.Errorf("site preview: scan %q: %w", dir, err)
	}

	layout := sitecfg.ResolveLayout(dir, siteFile, opts.ThemeDir, opts.AssetsDir)

	brand, err := sitecfg.LoadTheme(layout.Theme)
	if err != nil {
		return nil, fmt.Errorf("site preview: %w", err)
	}

	// Serve the theme's static assets plus the project's built frontend
	// when it has one (dev mode is no-cache). The resolved prefix also
	// feeds redirect validation, even when no asset set exists.
	assetPrefix := sitecfg.ResolveAssetPrefix(siteFile, opts.AssetPrefix)
	if err := sitecfg.ValidateAssetPrefix(assetPrefix); err != nil {
		return nil, fmt.Errorf("site preview: %w", err)
	}

	assets, err := sitecfg.LoadAssets(brand, opts.Dev, layout.Assets, assetPrefix)
	if err != nil {
		return nil, fmt.Errorf("site preview: %w", err)
	}

	return &inputs{
		source:      source,
		title:       title,
		sections:    sections,
		redirects:   sitecfg.ResolveRedirects(siteFile),
		assetPrefix: assetPrefix,
		layout:      layout,
		brand:       brand,
		assets:      assets,
	}, nil
}

// boot registers and bootstraps the in-process site kernel: config, search,
// optional mcp, site, web — in that order.
func boot(ctx context.Context, opts Options, in *inputs, siteProvider *siteprovider.Provider) (*hex.App, error) {
	cfg := memFS{
		"site.toml":   []byte(sitecfg.SiteConfig(in.title, opts.Dev, in.sections)),
		"server.toml": []byte(sitecfg.ServerConfig(opts.Addr)),
	}

	// Embedded provider defaults, lowest priority first.
	sources := []fs.FS{
		siteprovider.Configs(),
		webprovider.Configs(),
		searchprovider.Configs(),
	}

	// Boot order follows registration order: config, search, mcp, site, web.
	// The site provider mounts its routes and registers its MCP tools in
	// Boot, so it must come after search (its Register resolves the "search"
	// binding) and after mcp (whose Register binds "mcp", the tools' target),
	// and before web, whose Boot starts accepting requests — otherwise a
	// client can hit the router while routes and tools are still being
	// inserted.
	providers := []hexprovider.Service{
		&searchprovider.Provider{},
	}

	if opts.MCP {
		sources = append(sources, mcpprovider.Configs())
		providers = append(providers, &mcpprovider.Provider{})
	}

	providers = append(providers, siteProvider, &webprovider.Provider{})

	// Generated overrides win (highest priority last).
	sources = append(sources, cfg)

	// Config first: every other provider resolves the store in Register.
	providers = append([]hexprovider.Service{
		&configprovider.Provider{Sources: sources},
	}, providers...)

	kernel := hex.New()

	if err := kernel.Register(providers...); err != nil {
		return nil, fmt.Errorf("site preview: register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return nil, fmt.Errorf("site preview: bootstrap: %w", err)
	}

	return kernel, nil
}

// logServing records the resolved site description.
func logServing(opts Options, in *inputs) {
	logArgs := []any{
		"dir", opts.Dir, "addr", opts.Addr, "title", in.title, "sections", len(in.sections), "theme", in.layout.Theme,
	}

	if in.layout.Assets != "" {
		logArgs = append(logArgs, "assets", in.layout.Assets)
	}

	hexlog.Info("site: serving", logArgs...)
}

// logMCP records the exposed MCP endpoint, when there is one.
func logMCP(kernel *hex.App, opts Options) error {
	if !opts.MCP {
		return nil
	}

	server, err := container.Make[*mcp.Server](kernel, "mcp")
	if err != nil {
		return fmt.Errorf("site preview: resolve mcp server: %w", err)
	}

	hexlog.Info("site: MCP endpoint exposed",
		"addr", opts.Addr, "path", server.Path())

	return nil
}

// startWatcher runs the content watcher until sig is cancelled. The returned
// function waits for the watcher goroutine to exit.
func startWatcher(sig context.Context, dir string, siteProvider *siteprovider.Provider) func() {
	var wg sync.WaitGroup

	hexlog.Info("site: watching for content changes",
		"dir", dir, "interval", watchInterval, "debounce", watchDebounce)

	wg.Add(1)

	go func() {
		defer wg.Done()

		watch(sig, dir, func(ctx context.Context) (int, error) {
			if err := siteProvider.Reload(ctx); err != nil {
				return 0, err
			}

			return len(siteProvider.Site().Entries()), nil
		})
	}()

	return wg.Wait
}

// shutdown drains the kernel with a bounded context.
func shutdown(kernel *hex.App) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := kernel.Shutdown(ctx); err != nil {
		hexlog.Error("site: shutdown", "error", err)
	}
}
