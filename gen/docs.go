package gen

import (
	"fmt"
	"io/fs"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/site/export"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/site/preview"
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
// the directory the complete static artifact is written to, or the layout the
// live preview serves.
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

	// AssetsDir is the built frontend directory copied into the configured
	// asset prefix directory (default <out>/assets). Empty resolves through
	// site.toml's assets key, then the sibling public directories.
	AssetsDir string

	// Out is the default output directory; the --out flag overrides it.
	// Empty means DefaultDocsOut ("dist/wiki"). Ignored by the live
	// preview, which writes no artifact.
	Out string

	// Source, when set, is the content filesystem to build or preview
	// instead of os.DirFS(Dir). Dir may still resolve relative layout paths.
	Source fs.FS

	// Hooks is the optional hook registry the docs profile builds through.
	// Nil creates a fresh registry populated by scripts from Scripts.
	Hooks *hooks.Registry

	// Blocks is the optional Lua block registry. Nil creates a fresh registry
	// populated by scripts from Scripts.
	Blocks *lua.Blocks

	// Scripts is the Lua script source loaded into the docs profile. Nil
	// defaults to the content source FS (same-Source convention).
	Scripts fs.FS
}

// newDocsCommand builds the `docs` subcommand: it renders the application's
// docs source into the complete static site artifact through hex/site/export,
// or serves the same source live through hex/site/preview when --serve is set.
// Both resolve the one unified docs profile through hex/site/sitecfg, so
// Markdown options, frontmatter, theme, assets, site.toml markdown/search
// overrides, hooks and Lua blocks agree across static and served output.
func newDocsCommand(o Options) *cobra.Command {
	flags := &docsFlags{docs: o.Docs}

	defaultDir := o.Docs.Dir
	if defaultDir == "" {
		defaultDir = DefaultDocsDir
	}

	defaultOut := o.Docs.Out
	if defaultOut == "" {
		defaultOut = DefaultDocsOut
	}

	short := "Build or serve the documentation site"
	if o.Hidden {
		short = "Regenerate or serve the documentation site (internal)"
	}

	cmd := &cobra.Command{
		Use:    "docs",
		Short:  short,
		Hidden: o.Hidden,
		Long: "Build or serve the documentation site.\n\n" +
			"By default the command reads the application's docs source — the content tree,\n" +
			"its theme, and the frontend build directory declared in its site.toml — and\n" +
			"renders the complete static site into OUT: the index, every entry, section and\n" +
			"tag page, the A-Z lexicon, stats when the theme supplies a stats template, the\n" +
			"API page and OpenAPI spec when the content site.toml sets [api] spec (a local\n" +
			"path or http(s) URL), a 404, a redirect stub at each retired route,\n" +
			"search-index.json, graph.json, and the theme and project frontend assets.\n\n" +
			"The output directory is replaced only after a successful build, and an\n" +
			"existing asset directory (OUT/assets by default, or the content site.toml\n" +
			"asset_prefix subtree) is preserved, so a docs frontend can build straight\n" +
			"into it with no intermediate output; stale pages from an earlier run never\n" +
			"survive. Pages use root-relative links, so host the artifact at the domain\n" +
			"root.\n\n" +
			"With --serve the same source boots an in-process site application and serves\n" +
			"the rendered site on --addr instead of writing OUT. A route retired through an\n" +
			"entry's redirect_from frontmatter or a site.toml [[redirects]] declaration\n" +
			"answers 301 to the page that replaced it.\n" +
			"--watch rebuilds on source changes, swapping the new site in behind the\n" +
			"running routes; a broken edit is logged as an error and the previous site\n" +
			"keeps serving. --dev turns watching on unless --watch=false is passed; assets\n" +
			"are always served revalidating. --mcp additionally exposes the site's\n" +
			"read-only MCP tools. --serve-only flags (--watch, --addr, --dev, --mcp) are\n" +
			"rejected without --serve, and --out is ignored with it.\n\n" +
			"Paths resolve against the working directory: run the command from the\n" +
			"application root. Nothing is embedded in the binary, so an installed hex\n" +
			"still reads the app's docs source where it is invoked.",
		Example: "  # Build the complete artifact into dist/wiki (the default)\n" +
			"  hex gen docs\n\n" +
			"  # Preview on :8080, rebuilding while you edit\n" +
			"  hex gen docs --serve --watch\n\n" +
			"  # Build another project's docs source\n" +
			"  hex gen docs --dir path/to/docs --out dist/wiki",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return flags.run(cmd)
		},
	}

	cmd.Flags().StringVar(&flags.dir, "dir", defaultDir, "docs content tree")
	cmd.Flags().StringVar(&flags.out, "out", defaultOut, "output directory for the docs artifact (ignored with --serve)")
	cmd.Flags().StringVar(&flags.title, "title", o.Docs.Title, "site title (default: site.toml, else the humanized directory name)")
	cmd.Flags().StringVar(&flags.themeDir, "theme", o.Docs.ThemeDir, "theme directory (default: site.toml theme, else <dir>/theme, else <dir>/../theme)")
	cmd.Flags().StringVar(&flags.assetsDir, "assets", o.Docs.AssetsDir, "built frontend directory (default: site.toml assets, else the sibling public directories)")
	cmd.Flags().BoolVar(&flags.serve, "serve", false, "serve the docs site in the foreground instead of writing the artifact")
	cmd.Flags().BoolVar(&flags.watch, "watch", false, "rebuild on content changes (requires --serve; default: on with --dev)")
	cmd.Flags().StringVar(&flags.address, "addr", ":8080", "listen address (requires --serve)")
	cmd.Flags().BoolVar(&flags.dev, "dev", false, "watch by default (requires --serve)")
	cmd.Flags().BoolVar(&flags.withMCP, "mcp", false, "expose the site's read-only MCP tools at the configured path (requires --serve)")

	return cmd
}

// docsFlags holds one `gen docs` invocation's resolved flag values.
type docsFlags struct {
	docs      *DocsOptions
	dir       string
	out       string
	title     string
	themeDir  string
	assetsDir string
	address   string
	serve     bool
	watch     bool
	dev       bool
	withMCP   bool
}

// run dispatches to the live preview or the static artifact build, rejecting
// preview-only flags in artifact mode and resolving --dev's watch default.
func (f *docsFlags) run(cmd *cobra.Command) error {
	if !f.serve {
		for _, name := range []string{"watch", "addr", "dev", "mcp"} {
			if cmd.Flags().Changed(name) {
				return fmt.Errorf("gen docs: --%s requires --serve", name)
			}
		}

		if err := export.Export(cmd.Context(), export.Options{
			Dir:       f.dir,
			Out:       f.out,
			Title:     f.title,
			ThemeDir:  f.themeDir,
			AssetsDir: f.assetsDir,
			Source:    f.docs.Source,
			Hooks:     f.docs.Hooks,
			Blocks:    f.docs.Blocks,
			Scripts:   f.docs.Scripts,
		}); err != nil {
			return fmt.Errorf("gen docs: %w", err)
		}

		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "→", f.out)

		return nil
	}

	// --dev turns watching on unless the user chose explicitly.
	if !cmd.Flags().Changed("watch") {
		f.watch = f.dev
	}

	if err := preview.Serve(cmd.Context(), preview.Options{
		Dir:       f.dir,
		Addr:      f.address,
		Title:     f.title,
		ThemeDir:  f.themeDir,
		AssetsDir: f.assetsDir,
		Dev:       f.dev,
		Watch:     f.watch,
		MCP:       f.withMCP,
		Source:    f.docs.Source,
		Hooks:     f.docs.Hooks,
		Blocks:    f.docs.Blocks,
		Scripts:   f.docs.Scripts,
	}); err != nil {
		return fmt.Errorf("gen docs: %w", err)
	}

	return nil
}
