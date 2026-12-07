// Package serve implements `hex site serve`: boot a hex app in-process
// pointed at a markdown tree and serve the rendered documentation site in
// the foreground. With --watch (on by default under --dev) it polls the
// content tree and rebuilds the site on change. With --mcp it exposes the
// site's read-only MCP tools at the configured endpoint (default /mcp).
package serve

import (
	"context"
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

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
	"github.com/jordanbrauer/hex/site/theme"
	webprovider "github.com/jordanbrauer/hex/web/provider"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/site/sitecfg"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// New builds `hex site serve`. The CLI's own kernel (app) is not used: this
// command boots a dedicated site kernel so the rest of the CLI stays a plain
// scaffolder.
func New(app *hex.App) *cobra.Command {
	_ = app

	cmd := new(cobra.Command)

	cmd.Use = "serve [dir]"
	cmd.Short = "Serve a documentation site from a markdown tree"
	cmd.Long = long
	cmd.Example = example
	cmd.Args = cobra.MaximumNArgs(1)

	var (
		addr      string
		title     string
		themeDir  string
		assetsDir string
		dev       bool
		watch     bool
		withMCP   bool
	)

	cmd.Flags().StringVar(&addr, "addr", ":8080", "listen address")
	cmd.Flags().StringVar(&title, "title", "", "site title (default: site.toml, else the humanized directory name)")
	cmd.Flags().StringVar(&themeDir, "theme", "", "theme directory (default: site.toml theme, else <dir>/theme, else <dir>/../theme)")
	cmd.Flags().StringVar(&assetsDir, "assets", "", "built frontend directory to serve under /assets/ (default: site.toml assets, else <dir>/../public, else <dir>/public)")
	cmd.Flags().BoolVar(&dev, "dev", false, "disable asset hashing and caching")
	cmd.Flags().BoolVar(&watch, "watch", false, "rebuild on content changes (default: on with --dev)")
	cmd.Flags().BoolVar(&withMCP, "mcp", false, "expose the site's read-only MCP tools at the configured path (default \"/mcp\")")

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		dir := "content"
		if len(args) == 1 {
			dir = args[0]
		}

		// --dev turns watching on unless the user chose explicitly.
		if !cmd.Flags().Changed("watch") {
			watch = dev
		}

		return Serve(cmd.Context(), Options{
			Dir:       dir,
			Addr:      addr,
			Title:     title,
			ThemeDir:  themeDir,
			AssetsDir: assetsDir,
			Dev:       dev,
			Watch:     watch,
			MCP:       withMCP,
		})
	}

	return cmd
}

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

	// Dev disables asset hashing and caching.
	Dev bool

	// Watch rebuilds the site when content files change. The --watch flag
	// sets it, defaulting to on when --dev is passed.
	Watch bool

	// MCP exposes the site's read-only MCP tools (search_wiki, get_entry,
	// list_sections, list_tags) by registering mcp/provider in the serve
	// kernel. Off by default: serving a site opens no MCP endpoint unless
	// asked.
	MCP bool
}

// Serve boots the site application described by opts and blocks until
// SIGINT or SIGTERM, then shuts the kernel down.
func Serve(ctx context.Context, opts Options) error {
	in, err := resolveServeInputs(opts)
	if err != nil {
		return err
	}

	siteProvider := &siteprovider.Provider{Source: in.source, Theme: in.brand, Assets: in.assets}

	kernel, err := bootSite(ctx, opts, in, siteProvider)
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

// serveInputs is the resolved site description Serve boots the kernel from.
type serveInputs struct {
	source   fs.FS
	title    string
	sections []site.Section
	layout   sitecfg.Layout
	brand    theme.Theme
	assets   *asset.Assets
}

// resolveServeInputs loads site.toml, sections, theme, assets and layout, and
// fills in the defaults a flagless serve relies on.
func resolveServeInputs(opts Options) (*serveInputs, error) {
	dir := opts.Dir

	source := os.DirFS(dir)

	if _, err := fs.Stat(source, "."); err != nil {
		return nil, fmt.Errorf("site serve: content directory %q: %w", dir, err)
	}

	siteFile, err := sitecfg.LoadSiteFile(dir)
	if err != nil {
		return nil, fmt.Errorf("site serve: %w", err)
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
		return nil, fmt.Errorf("site serve: scan %q: %w", dir, err)
	}

	layout := sitecfg.ResolveLayout(dir, siteFile, opts.ThemeDir, opts.AssetsDir)

	brand, err := sitecfg.LoadTheme(layout.Theme)
	if err != nil {
		return nil, fmt.Errorf("site serve: %w", err)
	}

	// Serve the theme's static assets plus the project's built frontend
	// when it has one (dev mode is no-cache).
	assets, err := sitecfg.LoadAssets(brand, opts.Dev, layout.Assets)
	if err != nil {
		return nil, fmt.Errorf("site serve: %w", err)
	}

	return &serveInputs{
		source:   source,
		title:    title,
		sections: sections,
		layout:   layout,
		brand:    brand,
		assets:   assets,
	}, nil
}

// bootSite registers and bootstraps the in-process site kernel: config,
// search, optional mcp, site, web — in that order.
func bootSite(ctx context.Context, opts Options, in *serveInputs, siteProvider *siteprovider.Provider) (*hex.App, error) {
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
		return nil, fmt.Errorf("site serve: register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return nil, fmt.Errorf("site serve: bootstrap: %w", err)
	}

	return kernel, nil
}

// logServing records the resolved site description.
func logServing(opts Options, in *serveInputs) {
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
		return fmt.Errorf("site serve: resolve mcp server: %w", err)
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
