package gen

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/site/export"
)

// DefaultDocsDir is the docs content tree the `docs` command reads when
// DocsOptions.Dir is empty. It is the collocated layout a docs project uses —
// source under docs/wiki/, artifact under dist/wiki — so the same default
// serves the hex repository and a consumer application.
const DefaultDocsDir = "docs/wiki/content"

// DefaultDocsOut is the output directory the `docs` command writes when
// DocsOptions.Out is empty: the complete docs artifact under the
// application's generated dist/ tree.
const DefaultDocsOut = "dist/wiki"

// DocsOptions configures the `docs` command: the application's docs source and
// the directory the complete static artifact is written to.
//
// Unlike the man and Lua generators, the docs command does not derive its
// input from the command tree; it renders the application's own documentation
// project. All paths are relative to the working directory (absolute paths are
// taken as given), so the command is run from the application root and nothing
// is embedded in the binary.
//
// Options are ignored when Options.LuaOnly is set, because that mount adds only
// the `lua` subcommand.
type DocsOptions struct {
	// Dir is the docs content tree. Empty means DefaultDocsDir
	// ("docs/wiki/content").
	Dir string

	// Title overrides the site title. site.toml's title is the fallback,
	// then the humanized content directory name.
	Title string

	// ThemeDir is the theme directory. Empty resolves through site.toml's
	// theme key, then <Dir>/theme, then <Dir>/../theme.
	ThemeDir string

	// AssetsDir is the built frontend directory copied into
	// <out>/assets. Empty resolves through site.toml's assets key, then
	// the sibling public directories.
	AssetsDir string

	// Out is the default output directory; the --out flag overrides it.
	// Empty means DefaultDocsOut ("dist/wiki").
	Out string
}

// newDocsCommand builds the `docs` subcommand: it renders the application's
// docs source into the complete static site artifact through hex/site/export,
// the same static exporter `hex site build` uses.
func newDocsCommand(o Options) *cobra.Command {
	var out string

	defaultOut := o.Docs.Out
	if defaultOut == "" {
		defaultOut = DefaultDocsOut
	}

	short := "Build the documentation site artifact"
	if o.Hidden {
		short = "Regenerate the documentation site artifact (internal)"
	}

	cmd := &cobra.Command{
		Use:    "docs",
		Short:  short,
		Hidden: o.Hidden,
		Long: "Build the documentation site artifact.\n\n" +
			"Reads the application's docs source — the content tree, its theme, and the\n" +
			"frontend build directory declared in its site.toml — and renders the\n" +
			"complete static site into OUT: the index, every entry, section and tag page,\n" +
			"the A-Z lexicon, stats when the theme supplies a stats template, a 404,\n" +
			"search-index.json, graph.json, and the theme and project frontend assets.\n\n" +
			"The output directory is replaced only after a successful build, and an\n" +
			"existing OUT/assets directory is preserved, so a docs frontend can build\n" +
			"straight into it with no intermediate output; stale pages from an earlier\n" +
			"run never survive. Pages use root-relative links, so host the artifact at\n" +
			"the domain root.\n\n" +
			"Paths resolve against the working directory: run the command from the\n" +
			"application root. Nothing is embedded in the binary, so an installed hex\n" +
			"still reads the app's docs source where it is invoked.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir := o.Docs.Dir
			if dir == "" {
				dir = DefaultDocsDir
			}

			if err := export.Export(cmd.Context(), export.Options{
				Dir:       dir,
				Out:       out,
				Title:     o.Docs.Title,
				ThemeDir:  o.Docs.ThemeDir,
				AssetsDir: o.Docs.AssetsDir,
			}); err != nil {
				return fmt.Errorf("gen docs: %w", err)
			}

			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "→", out)

			return nil
		},
	}

	cmd.Flags().StringVar(&out, "out", defaultOut, "output directory for the docs artifact")

	return cmd
}
