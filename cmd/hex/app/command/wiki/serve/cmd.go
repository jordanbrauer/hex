// Package serve implements `hex wiki serve`: boot a hex app in-process
// pointed at a markdown tree and serve the rendered documentation site in
// the foreground.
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
		addr  string
		title string
		dev   bool
	)

	cmd.Flags().StringVar(&addr, "addr", ":8080", "listen address")
	cmd.Flags().StringVar(&title, "title", "", "site title (default: humanized directory name)")
	cmd.Flags().BoolVar(&dev, "dev", false, "disable asset hashing and caching")

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		dir := "content"
		if len(args) == 1 {
			dir = args[0]
		}

		return Serve(cmd.Context(), dir, addr, title, dev)
	}

	return cmd
}

// Serve boots the wiki application for dir and blocks until SIGINT or
// SIGTERM, then shuts the kernel down.
func Serve(ctx context.Context, dir, addr, title string, dev bool) error {
	source := os.DirFS(dir)

	if _, err := fs.Stat(source, "."); err != nil {
		return fmt.Errorf("wiki serve: content directory %q: %w", dir, err)
	}

	if title == "" {
		title = sitecfg.Humanize(filepath.Base(filepath.Clean(dir)))
	}

	sections, err := sitecfg.DiscoverSections(source)
	if err != nil {
		return fmt.Errorf("wiki serve: scan %q: %w", dir, err)
	}

	cfg := memFS{
		"wiki.toml":   []byte(sitecfg.SiteConfig(title, dev, sections)),
		"server.toml": []byte(sitecfg.ServerConfig(addr)),
	}

	kernel := hex.New()

	err = kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{
			wikiprovider.Configs(),
			webprovider.Configs(),
			searchprovider.Configs(),
			cfg, // generated overrides win (highest priority last)
		}},
		&webprovider.Provider{},
		&searchprovider.Provider{},
		&wikiprovider.Provider{Source: source, Dev: dev},
	)
	if err != nil {
		return fmt.Errorf("wiki serve: register providers: %w", err)
	}

	if err := kernel.Bootstrap(ctx); err != nil {
		return fmt.Errorf("wiki serve: bootstrap: %w", err)
	}

	defer shutdown(kernel)

	hexlog.Info("wiki: serving",
		"dir", dir, "addr", addr, "title", title, "sections", len(sections))

	sig, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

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
