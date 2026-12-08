// Package build implements `hex site build`: render a documentation site to
// static files, reusing the same render path as `hex site serve`.
package build

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/content"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/theme"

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

	cmd.Flags().StringVar(&out, "out", "dist", "output directory (wiped before writing)")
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

// Options configures Export.
type Options struct {
	// Dir is the content tree.
	Dir string

	// Out is the output directory; it is wiped before writing.
	Out string

	// Title overrides the site title (site.toml's title is the
	// fallback, then the humanized directory name).
	Title string

	// ThemeDir is the theme directory. Defaults through
	// sitecfg.ResolveLayout: site.toml's theme key, then <Dir>/theme, then
	// <Dir>/../theme.
	ThemeDir string

	// AssetsDir, when set, is copied into <out>/assets (the project's
	// built frontend output). Defaults through sitecfg.ResolveLayout:
	// site.toml's assets key, then <Dir>/../public, then <Dir>/public.
	AssetsDir string
}

// Export renders opts.Dir's site into opts.Out. The same site.Build +
// render.Renderer path as `hex site serve` runs, so pages cannot drift; the
// static export carries no hook registry, though — hooks are app-kernel state,
// so they apply to in-process builds only.
func Export(ctx context.Context, opts Options) error {
	in, err := resolveExportInputs(opts)
	if err != nil {
		return err
	}

	if err := safeOutputDir(opts.Out); err != nil {
		return err
	}

	built, err := site.Build(ctx, site.Options{
		Source:   in.source,
		Sections: in.sections,
		Info:     site.SiteInfo{Title: in.title},
		Mark:     in.mark,
	})
	if err != nil {
		return fmt.Errorf("site build: %w", err)
	}

	defer func() { _ = built.Close() }()

	r, err := render.New(built, render.Options{
		Theme:       in.brand,
		StaticURLs:  true, // exported pages live at <slug>/index.html
		IndexBudget: in.indexBudget,
	})
	if err != nil {
		return fmt.Errorf("site build: %w", err)
	}

	if err := os.RemoveAll(opts.Out); err != nil {
		return fmt.Errorf("site build: clear %q: %w", opts.Out, err)
	}

	write := func(rel string, fn func(io.Writer) error) error {
		return writeFile(opts.Out, rel, fn)
	}

	if err := write("index.html", r.Index); err != nil {
		return err
	}

	if err := write("404.html", r.NotFound); err != nil {
		return err
	}

	if err := writeEntries(write, built, r); err != nil {
		return err
	}

	if err := writeSections(write, built, r); err != nil {
		return err
	}

	if err := writeTags(write, built, r); err != nil {
		return err
	}

	if err := write("lexicon/index.html", r.Lexicon); err != nil {
		return err
	}

	// The provider-owned stats page is exported only when the theme renders
	// it, matching the served route's HasPage guard.
	if r.HasPage(render.StatsPage) {
		if err := write(path.Join(strings.TrimPrefix(render.StatsSlug, "/"), "index.html"), r.Stats); err != nil {
			return err
		}
	}

	if err := writeJSON(write, "search-index.json", r.SearchIndexJSON); err != nil {
		return err
	}

	if err := writeJSON(write, "graph.json", r.GraphJSON); err != nil {
		return err
	}

	if err := write("search/index.html", func(w io.Writer) error {
		return staticSearchPage(w, in.title)
	}); err != nil {
		return err
	}

	return writeAssets(opts.Out, in)
}

// writeFunc writes one rendered artifact to rel under the output directory.
type writeFunc func(rel string, fn func(io.Writer) error) error

// exportInputs is the resolved site description Export renders from.
type exportInputs struct {
	source      fs.FS
	title       string
	sections    []site.Section
	brand       theme.Theme
	layout      sitecfg.Layout
	mark        content.Markdown
	indexBudget int
}

// resolveExportInputs loads site.toml, sections, theme and layout, and fills
// in the defaults a flagless build relies on.
func resolveExportInputs(opts Options) (*exportInputs, error) {
	dir := opts.Dir

	source := os.DirFS(dir)

	if _, err := os.Stat(dir); err != nil {
		return nil, fmt.Errorf("site build: content directory %q: %w", dir, err)
	}

	siteFile, err := sitecfg.LoadSiteFile(dir)
	if err != nil {
		return nil, fmt.Errorf("site build: %w", err)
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
		return nil, fmt.Errorf("site build: scan %q: %w", dir, err)
	}

	layout := sitecfg.ResolveLayout(dir, siteFile, opts.ThemeDir, opts.AssetsDir)

	brand, err := sitecfg.LoadTheme(layout.Theme)
	if err != nil {
		return nil, fmt.Errorf("site build: %w", err)
	}

	in := &exportInputs{
		source:   source,
		title:    title,
		sections: sections,
		brand:    brand,
		layout:   layout,
		mark:     sitecfg.MarkdownPipeline(siteFile),
	}

	if siteFile != nil {
		in.indexBudget = siteFile.Search.IndexBudget
	}

	return in, nil
}

// writeEntries writes one index.html per entry page.
func writeEntries(write writeFunc, built *site.Site, r *render.Renderer) error {
	for _, entry := range built.Entries() {
		if err := write(path.Join(entry.Slug, "index.html"), func(w io.Writer) error {
			return r.Entry(w, entry)
		}); err != nil {
			return err
		}
	}

	return nil
}

// writeSections writes one index.html per section landing page. The root
// fallback is index.html itself, so it is skipped.
func writeSections(write writeFunc, built *site.Site, r *render.Renderer) error {
	for _, section := range built.Sections() {
		if section.Prefix == "/" || section.Prefix == "" {
			continue
		}

		if err := write(path.Join(section.Prefix, "index.html"), func(w io.Writer) error {
			return r.Section(w, section)
		}); err != nil {
			return err
		}
	}

	return nil
}

// writeTags writes the tag index and one page per tag.
func writeTags(write writeFunc, built *site.Site, r *render.Renderer) error {
	if err := write("tags/index.html", r.Tags); err != nil {
		return err
	}

	for _, tag := range built.Tags() {
		t := site.Tag{Display: tag.Display, Slug: tag.Slug}
		if err := write(path.Join("tag", t.Slug, "index.html"), func(w io.Writer) error {
			return r.Tag(w, t)
		}); err != nil {
			return err
		}
	}

	return nil
}

// writeJSON writes a JSON payload produced on demand.
func writeJSON(write writeFunc, rel string, encode func() ([]byte, error)) error {
	return write(rel, func(w io.Writer) error {
		body, err := encode()
		if err != nil {
			return err
		}

		_, err = w.Write(body)

		return err
	})
}

// writeAssets copies the theme's static assets and the project's built
// frontend, when it has one, into out/assets.
func writeAssets(out string, in *exportInputs) error {
	// Theme static assets (css/js the theme ships as source, e.g. code
	// highlighting styles). A project's built frontend is copied alongside
	// them — resolved from --assets, site.toml, or the sibling public/ dir
	// — since hex builds no frontend itself.
	if themeAssets := in.brand.Assets(); themeAssets != nil {
		if err := copyFS(themeAssets, filepath.Join(out, "assets")); err != nil {
			return err
		}
	}

	if in.layout.Assets != "" {
		if err := copyFS(os.DirFS(in.layout.Assets), filepath.Join(out, "assets")); err != nil {
			return err
		}
	}

	return nil
}

// copyFS writes every file in fsys into dir, preserving relative paths.
func copyFS(fsys fs.FS, dir string) error {
	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || strings.HasSuffix(p, ".md") {
			return nil
		}

		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("site build: read asset %s: %w", p, err)
		}

		return writeFile(dir, p, func(w io.Writer) error {
			_, werr := w.Write(data)

			return werr
		})
	})
}

// safeOutputDir refuses obviously destructive output paths.
func safeOutputDir(out string) error {
	clean := filepath.Clean(out)

	switch clean {
	case ".", "..", "/", "":
		return fmt.Errorf("site build: refusing to use %q as output directory", out)
	}

	if filepath.IsAbs(clean) && filepath.Dir(clean) == "/" && len(clean) <= 2 {
		return fmt.Errorf("site build: refusing to use %q as output directory", out)
	}

	return nil
}

// writeFile creates dir/rel and renders into it.
func writeFile(dir, rel string, fn func(io.Writer) error) error {
	full := filepath.Join(dir, filepath.FromSlash(rel))

	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil { //nolint:gosec // G301: built site files are served publicly; 0755 is intended
		return fmt.Errorf("site build: mkdir %s: %w", filepath.Dir(full), err)
	}

	f, err := os.Create(full) //nolint:gosec // G304: path is a content-derived slug under the validated output root
	if err != nil {
		return fmt.Errorf("site build: create %s: %w", full, err)
	}

	if err := fn(f); err != nil {
		_ = f.Close()

		return fmt.Errorf("site build: render %s: %w", full, err)
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("site build: close %s: %w", full, err)
	}

	return nil
}

// staticSearchPage renders a self-contained client-side search page that
// filters /search-index.json in the browser. Its fields mirror the index
// payload's searchable documents (see render.SearchIndexJSON), and results
// render through text nodes so page titles and summaries cannot inject HTML.
func staticSearchPage(w io.Writer, siteTitle string) error {
	page := `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Search · ` + escapeHTML(siteTitle) + `</title>
<style>body{font-family:system-ui,sans-serif;max-width:46rem;margin:2rem auto;padding:0 1.25rem;line-height:1.6}input{width:100%;padding:.5rem;font-size:1rem}li{margin:.5rem 0}.muted{color:#6b7280}</style>
</head>
<body>
<h1>Search</h1>
<form onsubmit="event.preventDefault();run()"><input id="q" type="search" placeholder="Search the docs…" autofocus></form>
<ul id="results"></ul>
<script>
const INDEX_URL = '/search-index.json';
// The searchable fields of each search-index.json document.
const FIELDS = ['title', 'aliases', 'summary', 'tags', 'infobox', 'body'];
const idx = fetch(INDEX_URL).then(r => r.json()).catch(() => ({docs: []}));
function el(tag, text) {
  const e = document.createElement(tag);
  if (text) e.textContent = text;
  return e;
}
function haystack(doc) {
  return FIELDS.map(f => doc[f] || '').join(' ').toLowerCase();
}
function result(doc) {
  const li = el('li');
  const a = document.createElement('a');
  a.href = doc.url || doc.id || '/';
  a.textContent = doc.title || doc.id || doc.url;
  li.appendChild(a);
  const snippet = doc.summary || (doc.body || '').slice(0, 140);
  if (snippet) { const p = el('p', snippet); p.className = 'muted'; li.appendChild(p); }
  return li;
}
function clear(out) {
  while (out.firstChild) out.removeChild(out.firstChild);
}
function render(docs, q) {
  const out = document.getElementById('results');
  clear(out);
  const terms = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (!terms.length) return;
  const hits = docs.filter(d => {
    const text = haystack(d);
    return terms.every(t => text.includes(t));
  });
  if (!hits.length) { out.appendChild(el('li', 'No results for “' + q + '”.')); return; }
  for (const d of hits.slice(0, 25)) {
    out.appendChild(result(d));
  }
}
async function run() {
  const q = document.getElementById('q').value.trim();
  if (!q) { clear(document.getElementById('results')); return; }
  render((await idx).docs || [], q);
}
</script>
</body>
</html>
`

	_, err := io.WriteString(w, page)

	return err
}

// escapeHTML escapes the site title for the static page.
func escapeHTML(s string) string {
	var b strings.Builder

	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}
