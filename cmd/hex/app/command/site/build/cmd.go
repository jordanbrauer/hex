// Package build implements `hex site build`: render a documentation site to
// static files, reusing the same render and export path as `hex site serve`
// and `hex gen docs`.
package build

import (
	"context"
	_ "embed"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/site/export"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// New builds `hex site build`.
func New(app *hex.App) *cobra.Command {
	_ = app

	cmd := new(cobra.Command)

	cmd.Use = "build [dir]"
	cmd.Short = "Render a documentation site to static files"
	cmd.Long = long
	cmd.Example = example
	cmd.Args = cobra.MaximumNArgs(1)

	var (
		out       string
		title     string
		themeDir  string
		assetsDir string
	)

	cmd.Flags().StringVar(&out, "out", "dist", "output directory (replaced after a successful build; an existing assets/ dir is preserved)")
	cmd.Flags().StringVar(&title, "title", "", "site title (default: site.toml, else the humanized directory name)")
	cmd.Flags().StringVar(&themeDir, "theme", "", "theme directory (default: site.toml theme, else <dir>/theme, else <dir>/../theme)")
	cmd.Flags().StringVar(&assetsDir, "assets", "", "built frontend directory to copy into out/assets (default: site.toml assets, else <dir>/../public, else <dir>/public)")

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		dir := "content"
		if len(args) == 1 {
			dir = args[0]
		}

		return Export(cmd.Context(), Options{
			Dir: dir, Out: out, Title: title, ThemeDir: themeDir, AssetsDir: assetsDir,
		})
	}

	return cmd
}

// Options configures Export. It is the static-export configuration itself
// (hex/site/export), aliased here so the `hex site build` command keeps its
// existing call sites while the pipeline lives in the framework package that
// `hex gen docs` shares.
type Options = export.Options

// Export renders opts.Dir's site into opts.Out through the shared static
// exporter. It is the `hex site build` wrapper around hex/site/export; new
// callers should use export.Export directly.
func Export(ctx context.Context, opts Options) error {
	return export.Export(ctx, opts)
}
