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
	"github.com/jordanbrauer/hex/wiki"
	wikiprovider "github.com/jordanbrauer/hex/wiki/provider"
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
		title = humanize(filepath.Base(filepath.Clean(dir)))
	}

	sections, err := discoverSections(source)
	if err != nil {
		return fmt.Errorf("wiki serve: scan %q: %w", dir, err)
	}

	cfg := memFS{
		"wiki.toml":   []byte(siteConfig(title, dev, sections)),
		"server.toml": []byte(serverConfig(addr)),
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

// discoverSections derives sections from the content tree's first-level
// directories. Files at the root belong to no section.
func discoverSections(source fs.FS) ([]wiki.Section, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}

	var sections []wiki.Section

	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue
		}

		sections = append(sections, wiki.Section{
			Name:   e.Name(),
			Prefix: "/" + e.Name() + "/",
			Title:  humanize(e.Name()),
		})
	}

	return sections, nil
}

// siteConfig renders the generated wiki config namespace.
func siteConfig(title string, dev bool, sections []wiki.Section) string {
	var b strings.Builder

	b.WriteString("[site]\n")
	fmt.Fprintf(&b, "title = %s\n", tomlString(title))
	b.WriteString("description = \"\"\n\n")
	b.WriteString("[theme]\n")
	fmt.Fprintf(&b, "dev = %t\n", dev)

	for _, s := range sections {
		b.WriteString("\n[[sections]]\n")
		fmt.Fprintf(&b, "name = %s\n", tomlString(s.Name))
		fmt.Fprintf(&b, "prefix = %s\n", tomlString(s.Prefix))
		fmt.Fprintf(&b, "title = %s\n", tomlString(s.Title))
	}

	return b.String()
}

// serverConfig renders the generated server config namespace.
func serverConfig(addr string) string {
	return fmt.Sprintf("address = %s\n", tomlString(addr))
}

// tomlString quotes a TOML basic string, stripping characters that would
// need escapes the generator does not emit.
func tomlString(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '"' || r == '\n' || r == '\r' || r == '\\' || r == '\t' {
			return -1
		}

		return r
	}, s)

	return `"` + s + `"`
}

// acronyms keep their casing when a directory name is humanized, so hex's
// own docs tree reads "ADR", "MCP", and "CLI" rather than "Adr", "Mcp".
var acronyms = map[string]string{
	"adr": "ADR", "api": "API", "cli": "CLI", "http": "HTTP", "id": "ID",
	"json": "JSON", "lua": "Lua", "mcp": "MCP", "sql": "SQL", "tui": "TUI",
	"ui": "UI", "url": "URL", "yml": "YAML", "yaml": "YAML", "toml": "TOML",
}

// humanize turns a path segment into a display label.
func humanize(s string) string {
	s = strings.NewReplacer("-", " ", "_", " ").Replace(strings.TrimSpace(s))

	if s == "" {
		return s
	}

	if a, ok := acronyms[strings.ToLower(s)]; ok {
		return a
	}

	r := []rune(s)
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]

	return string(r)
}
