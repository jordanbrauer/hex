// Package serve implements `hex wiki serve`: boot a hex app in-process
// pointed at a markdown tree and serve the rendered documentation site in
// the foreground. With --watch (on by default under --dev) it polls the
// content tree and rebuilds the site on change.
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
	configprovider "github.com/jordanbrauer/hex/config/provider"
	hexlog "github.com/jordanbrauer/hex/log"
	searchprovider "github.com/jordanbrauer/hex/search/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"
	wikiprovider "github.com/jordanbrauer/hex/wiki/provider"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/wiki/sitecfg"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// New builds `hex wiki serve`. The CLI's own kernel (app) is not used: this
// command boots a dedicated wiki kernel so the rest of the CLI stays a plain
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
	)

	cmd.Flags().StringVar(&addr, "addr", ":8080", "listen address")
	cmd.Flags().StringVar(&title, "title", "", "site title (default: wiki.toml, else the humanized directory name)")
	cmd.Flags().StringVar(&themeDir, "theme", "", "theme directory (default: <dir>/theme)")
	cmd.Flags().StringVar(&assetsDir, "assets", "", "built frontend directory to serve under /assets/")
	cmd.Flags().BoolVar(&dev, "dev", false, "disable asset hashing and caching")
	cmd.Flags().BoolVar(&watch, "watch", false, "rebuild on content changes (default: on with --dev)")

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

	// Title overrides the site title (wiki.toml's site.title is the
	// fallback, then the humanized directory name).
	Title string

	// ThemeDir is the theme directory. Defaults to <Dir>/theme.
	ThemeDir string

	// AssetsDir, when set, serves a built frontend directory under the
	// asset prefix (overrides same-named theme assets).
	AssetsDir string

	// Dev disables asset hashing and caching.
	Dev bool

	// Watch rebuilds the site when content files change. The --watch flag
	// sets it, defaulting to on when --dev is passed.
	Watch bool
}

// Serve boots the wiki application described by opts and blocks until
// SIGINT or SIGTERM, then shuts the kernel down.
func Serve(ctx context.Context, opts Options) error {
	dir := opts.Dir

	source := os.DirFS(dir)

	if _, err := fs.Stat(source, "."); err != nil {
		return fmt.Errorf("wiki serve: content directory %q: %w", dir, err)
	}

	siteFile, err := sitecfg.LoadSiteFile(dir)
	if err != nil {
		return fmt.Errorf("wiki serve: %w", err)
	}

	title := opts.Title
	if title == "" && siteFile != nil {
		title = siteFile.Site.Title
	}

	if title == "" {
		title = sitecfg.Humanize(filepath.Base(filepath.Clean(dir)))
	}

	sections, err := sitecfg.ResolveSections(siteFile, source)
	if err != nil {
		return fmt.Errorf("wiki serve: scan %q: %w", dir, err)
	}

	brand, err := sitecfg.LoadTheme(dir, opts.ThemeDir)
	if err != nil {
		return fmt.Errorf("wiki serve: %w", err)
	}

	// Serve the theme's static assets (the project's built frontend is
	// its own concern; dev mode is no-cache).
	assets, err := sitecfg.LoadAssets(brand, opts.Dev, opts.AssetsDir)
	if err != nil {
		return fmt.Errorf("wiki serve: %w", err)
	}

	cfg := memFS{
		"wiki.toml":   []byte(sitecfg.SiteConfig(title, opts.Dev, sections)),
		"server.toml": []byte(sitecfg.ServerConfig(opts.Addr)),
	}

	kernel := hex.New()

	wikiProvider := &wikiprovider.Provider{Source: source, Theme: brand, Assets: assets}

	// Boot order follows registration order: config, search, wiki, web.
	// The wiki provider mounts its routes in Boot, so it must come before
	// web/provider, whose Boot starts accepting requests — otherwise a
	// client can hit the router while routes are still being inserted
	// (search before wiki because wiki.Register resolves the "search"
	// binding).
	err = kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{
			wikiprovider.Configs(),
			webprovider.Configs(),
			searchprovider.Configs(),
			cfg, // generated overrides win (highest priority last)
		}},
		&searchprovider.Provider{},
		wikiProvider,
		&webprovider.Provider{},
	)
	if err != nil {
		return fmt.Errorf("wiki serve: register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return fmt.Errorf("wiki serve: bootstrap: %w", err)
	}

	defer shutdown(kernel)

	sig, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	hexlog.Info("wiki: serving",
		"dir", dir, "addr", opts.Addr, "title", title, "sections", len(sections))

	if opts.Watch {
		var wg sync.WaitGroup

		hexlog.Info("wiki: watching for content changes",
			"dir", dir, "interval", watchInterval, "debounce", watchDebounce)

		wg.Add(1)

		go func() {
			defer wg.Done()

			watch(sig, dir, func(ctx context.Context) (int, error) {
				if err := wikiProvider.Reload(ctx); err != nil {
					return 0, err
				}

				return len(wikiProvider.Site().Entries()), nil
			})
		}()

		defer wg.Wait()
	}

	<-sig.Done()
	hexlog.Info("wiki: shutdown signalled")

	return nil
}

// shutdown drains the kernel with a bounded context.
func shutdown(kernel *hex.App) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := kernel.Shutdown(ctx); err != nil {
		hexlog.Error("wiki: shutdown", "error", err)
	}
}
