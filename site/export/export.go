// Package export renders a documentation site to a static artifact: the
// index, every entry, section, tag and lexicon page, the stats page when the
// theme supplies one, the API docs page and local OpenAPI spec artifact when
// the content site.toml declares [api] spec, a 404, one redirect artifact per
// declared `redirect_from` or site.toml `[[redirects]]` route,
// search-index.json, graph.json, and the theme and project frontend assets
// under the configured asset prefix (default /assets/).
//
// It is the reusable static half of the docs tooling. `hex gen docs` is the
// app-facing entry point; both it and the live preview (`hex gen docs --serve`,
// via hex/site/preview) resolve the one unified docs profile through
// hex/site/sitecfg and compose site.Build and site/render, so Markdown,
// frontmatter, theme, assets, site config, hooks, and Lua blocks cannot drift
// between served and exported output.
//
// Export renders into a staging tree beside the output directory and swaps it
// in only after a successful build. A failed build leaves the previous
// artifact untouched, stale pages never survive a rebuild, and an existing
// <out>/<asset-prefix> directory (default <out>/assets) is preserved — the
// layout where a docs frontend builds straight into the artifact's asset
// directory with no intermediate output.
package export

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/sitecfg"
)

// Options configures Export.
type Options struct {
	// Dir is the content tree.
	Dir string

	// Source, when set, is the content filesystem Export reads pages and
	// site.toml from instead of os.DirFS(Dir). Dir may still anchor relative
	// layout paths.
	Source fs.FS

	// Out is the output directory. It is replaced only after a successful
	// build: pages render into a staging tree beside it, an existing
	// <Out>/<asset-prefix> directory (default <Out>/assets) is carried over,
	// and the result is swapped in. Stale pages and JSON payloads never
	// survive; assets do.
	Out string

	// Title overrides the site title (site.toml's title is the fallback,
	// then the humanized directory name).
	Title string

	// ThemeDir is the theme directory. Defaults through
	// sitecfg.ResolveLayout: site.toml's theme key, then <Dir>/theme, then
	// <Dir>/../theme.
	ThemeDir string

	// AssetsDir, when set, is copied into <out>/<asset-prefix> (the project's
	// built frontend output; default <out>/assets). Defaults through
	// sitecfg.ResolveLayout: site.toml's assets key, then <Dir>/../public,
	// then <Dir>/public.
	AssetsDir string

	// AssetPrefix overrides the URL prefix the exported asset tree is written
	// under and templates resolve asset URLs through. When empty, the content
	// site.toml's asset_prefix key applies, then the default "/assets/".
	// Redirect validation reserves the resolved prefix, matching the served
	// site's asset route.
	AssetPrefix string

	// Redirects declares permanent redirects in code, alongside the content
	// tree's site.toml [[redirects]] declarations and per-entry redirect_from
	// frontmatter. It is the programmatic form for a redirect whose target is
	// a section landing page; sources and targets follow
	// site.Options.Redirects's validation.
	Redirects []site.Redirect

	// Extensions are extra goldmark extensions applied after the site's
	// pipeline (for example the Lua :::block extension). The profile already
	// attaches the Lua block extension when scripts register blocks or Blocks
	// is supplied; Extensions appends caller extenders after it.
	Extensions []goldmark.Extender

	// Hooks is the optional hook registry the profile builds through. Nil
	// creates a fresh registry populated by scripts from Scripts.
	Hooks *hooks.Registry

	// Blocks is the optional Lua block registry. Nil creates a fresh registry
	// populated by scripts from Scripts.
	Blocks *lua.Blocks

	// Scripts is the Lua script source loaded into the profile. Nil defaults
	// to the content source FS (same-Source convention), so scripts placed in
	// the docs source apply to static and served builds alike.
	Scripts fs.FS
}

// Export renders opts.Dir's site into opts.Out through the same unified docs
// profile (content source, site.toml config, theme, assets, Markdown,
// hooks, and Lua blocks) the live preview uses, so served and exported output
// cannot drift.
func Export(ctx context.Context, opts Options) error {
	in, err := resolveExportInputs(opts)
	if err != nil {
		return err
	}

	defer func() { _ = in.profile.Close() }()

	if err := safeOutputDir(opts.Out); err != nil {
		return err
	}

	if err := checkFrontendLocation(in.profile.Layout.Assets, opts.Out, in.assetDir()); err != nil {
		return err
	}

	built, err := site.Build(ctx, in.profile.SiteOptions())
	if err != nil {
		return fmt.Errorf("site export: %w", err)
	}

	defer func() { _ = built.Close() }()

	r, err := render.New(built, in.profile.RenderOptions(true))
	if err != nil {
		return fmt.Errorf("site export: %w", err)
	}

	defer func() { _ = r.Close() }()

	// Render into a staging tree beside the output directory, then swap it
	// in: a failed build leaves the previous artifact untouched, and the
	// swap drops every file the new build did not write. Same-parent
	// staging keeps the final rename atomic.
	staging, err := stageOutputDir(opts.Out)
	if err != nil {
		return err
	}

	defer func() { _ = os.RemoveAll(staging) }()

	if err := preserveOutputAssets(opts.Out, staging, in.assetDir()); err != nil {
		return err
	}

	write := func(rel string, fn func(io.Writer) error) error {
		return writeFile(staging, rel, fn)
	}

	if err := writeArtifacts(write, built, r, in, staging); err != nil {
		return err
	}

	return swapOutputDir(staging, opts.Out)
}

// writeArtifacts renders the site's pages, redirect stubs, JSON payloads and
// assets into the staging tree. The caller owns the staging/swapping lifecycle.
func writeArtifacts(write writeFunc, built *site.Site, r *render.Renderer, in *exportInputs, out string) error {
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

	// Redirect artifacts are standalone documents, not theme pages: they
	// are never indexed as content and never carry the theme's chrome.
	if err := writeRedirects(write, built); err != nil {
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

	// The API page and local OpenAPI spec artifact are exported only when
	// [api] spec is configured and the theme supplies the api template,
	// matching the served routes' guards.
	if err := writeAPIArtifacts(write, built, r); err != nil {
		return err
	}

	if err := writeJSON(write, "search-index.json", r.SearchIndexJSON); err != nil {
		return err
	}

	if err := writeJSON(write, "graph.json", r.GraphJSON); err != nil {
		return err
	}

	if err := write("search/index.html", func(w io.Writer) error {
		return staticSearchPage(w, in.profile.Info.Title)
	}); err != nil {
		return err
	}

	return writeAssets(out, in)
}

// writeFunc writes one rendered artifact to rel under the output directory.
type writeFunc func(rel string, fn func(io.Writer) error) error

// exportInputs is the resolved unified docs profile Export renders from.
type exportInputs struct {
	profile *sitecfg.Profile
}

// assetDir returns the on-disk output directory the asset prefix maps to
// inside the artifact ("assets" for the default /assets/).
func (in *exportInputs) assetDir() string {
	return filepath.FromSlash(strings.Trim(in.profile.AssetPrefix, "/"))
}

// resolveExportInputs resolves the unified docs profile, so export reads
// site.toml, theme, assets, Markdown options, hooks and scripts exactly like
// the live preview.
func resolveExportInputs(opts Options) (*exportInputs, error) {
	prof, err := sitecfg.ResolveProfile(sitecfg.ProfileOptions{
		Dir:         opts.Dir,
		Source:      opts.Source,
		Title:       opts.Title,
		ThemeDir:    opts.ThemeDir,
		AssetsDir:   opts.AssetsDir,
		AssetPrefix: opts.AssetPrefix,
		Redirects:   opts.Redirects,
		Hooks:       opts.Hooks,
		Blocks:      opts.Blocks,
		Scripts:     opts.Scripts,
		Extensions:  opts.Extensions,
	})
	if err != nil {
		return nil, fmt.Errorf("site export: %w", err)
	}

	return &exportInputs{profile: prof}, nil
}

// writeAPIArtifacts writes the optional API docs page and, for a local spec
// source, the OpenAPI document beside it under render.APISlug. A remote URL
// source is referenced directly by the page, so no spec file is emitted.
func writeAPIArtifacts(write writeFunc, built *site.Site, r *render.Renderer) error {
	api := built.API()
	if !api.Enabled() || !r.HasPage(render.APIPage) {
		return nil
	}

	dir := strings.TrimPrefix(render.APISlug, "/")
	if err := write(path.Join(dir, "index.html"), r.API); err != nil {
		return err
	}

	if len(api.Spec) == 0 || api.SpecName == "" {
		return nil
	}

	return write(path.Join(dir, api.SpecName), func(w io.Writer) error {
		_, err := w.Write(api.Spec)

		return err
	})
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

// redirectPageTemplate is the standalone document a static build writes at a
// retired route: a meta refresh and a canonical link send the reader to the
// page that replaced it, and noindex keeps crawlers from indexing the stub.
const redirectPageTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Redirecting...</title>
<link rel="canonical" href="%[1]s">
<meta name="robots" content="noindex">
<meta http-equiv="refresh" content="0; url=%[1]s">
</head>
<body>
<p>This page has moved to <a href="%[1]s">%[1]s</a>.</p>
</body>
</html>
`

// writeRedirects writes one directory-style redirect artifact per declared
// redirect, at the retired route. A source that collides with a page or route
// never reaches here: site.Build rejects it.
func writeRedirects(write writeFunc, built *site.Site) error {
	for _, redirect := range built.Redirects() {
		target := staticRedirectTarget(redirect.To)
		rel := path.Join(strings.TrimPrefix(redirect.From, "/"), "index.html")

		if err := write(rel, func(w io.Writer) error {
			return staticRedirectPage(w, target)
		}); err != nil {
			return err
		}
	}

	return nil
}

// staticRedirectPage renders the redirect document that sends a browser to
// target.
func staticRedirectPage(w io.Writer, target string) error {
	escaped := html.EscapeString(target)

	_, err := fmt.Fprintf(w, redirectPageTemplate, escaped)
	if err != nil {
		return fmt.Errorf("site export: write redirect: %w", err)
	}

	return nil
}

// staticRedirectTarget renders a redirect target as the URL a static host
// serves: entry pages are directories ("<slug>/index.html"), so the browser is
// sent to "<slug>/", while a section prefix already ends in "/".
func staticRedirectTarget(to string) string {
	if to == "/" {
		return "/"
	}

	return strings.TrimSuffix(to, "/") + "/"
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
// frontend, when it has one, into out's configured asset directory (default
// out/assets). Later layers overwrite earlier ones: the previous build's
// assets are the base (preserveOutputAssets), this run's theme assets refresh
// the files the theme owns, and the project frontend resolved from site.toml
// wins over both, so the project's own frontend stays authoritative over theme
// files — the same project-frontend-over-theme precedence
// sitecfg.LoadAssets serves with.
func writeAssets(out string, in *exportInputs) error {
	assetDir := in.assetDir()

	// Theme static assets (css/js the theme ships as source, e.g. code
	// highlighting styles). A project's built frontend is copied alongside
	// them — resolved from site.toml or the sibling public/ dir — since hex
	// builds no frontend itself.
	if themeAssets := in.profile.Theme.Assets(); themeAssets != nil {
		if err := copyFS(themeAssets, filepath.Join(out, assetDir)); err != nil {
			return err
		}
	}

	if frontend := in.profile.Layout.Assets; frontend != "" {
		info, err := os.Stat(frontend)
		if err != nil {
			return fmt.Errorf("site export: project frontend %q: %w", frontend, err)
		}

		if !info.IsDir() {
			return fmt.Errorf("site export: project frontend %q: not a directory", frontend)
		}

		if err := copyFS(os.DirFS(frontend), filepath.Join(out, assetDir)); err != nil {
			return fmt.Errorf("site export: copy project frontend %q: %w", frontend, err)
		}
	}

	return nil
}

// stageOutputDir creates the temporary tree the site renders into. It lives
// beside out, not inside it, so the final rename stays on one filesystem and
// a failure never touches the previous artifact.
func stageOutputDir(out string) (string, error) {
	parent := filepath.Dir(filepath.Clean(out))

	if err := os.MkdirAll(parent, 0o755); err != nil { //nolint:gosec // G301: built site directories are served publicly; 0755 is intended
		return "", fmt.Errorf("site export: create output parent %q: %w", parent, err)
	}

	staging, err := os.MkdirTemp(parent, "."+filepath.Base(filepath.Clean(out))+".tmp-*")
	if err != nil {
		return "", fmt.Errorf("site export: create staging directory in %q: %w", parent, err)
	}

	// MkdirTemp creates 0700; the staging tree becomes the published output
	// root, so give it the mode the renderer's own directories use.
	if err := os.Chmod(staging, 0o755); err != nil { //nolint:gosec // G302: built site directories are served publicly; 0755 is intended
		_ = os.RemoveAll(staging)

		return "", fmt.Errorf("site export: set mode on staging directory %q: %w", staging, err)
	}

	return staging, nil
}

// checkFrontendLocation refuses a project frontend that lives inside the output
// directory but outside its asset tree: the swap replaces out wholesale, so
// such a source would be deleted with it. A frontend that builds straight into
// <out>/<asset-prefix> (default <out>/assets) is the layout the exporter
// preserves.
func checkFrontendLocation(assets, out, assetDir string) error {
	if assets == "" {
		return nil
	}

	assetsAbs, err := filepath.Abs(assets)
	if err != nil {
		return fmt.Errorf("site export: resolve project frontend %q: %w", assets, err)
	}

	outAbs, err := filepath.Abs(out)
	if err != nil {
		return fmt.Errorf("site export: resolve output directory %q: %w", out, err)
	}

	rel, err := filepath.Rel(outAbs, assetsAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil // outside the output tree
	}

	if assetDir != "" && rel == assetDir {
		return nil // the preserved frontend output, not a source to be copied
	}

	return fmt.Errorf(
		"site export: project frontend %q is inside the output directory %q, which the build replaces; build the frontend outside it or into %q",
		assets, out, filepath.Join(out, assetDir),
	)
}

// preserveOutputAssets carries out's existing asset directory into the staging
// tree, so a docs frontend that builds straight into <out>/<asset-prefix>
// (default <out>/assets; the agreed layout: no separate frontend intermediate)
// survives a rebuild. Every other file in out is previous output and is dropped
// by the swap.
func preserveOutputAssets(out, staging, assetDir string) error {
	if assetDir == "" {
		return nil // an asset prefix at the site root has no dedicated directory
	}

	outInfo, err := os.Stat(out)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // first build
	}

	if err != nil {
		return fmt.Errorf("site export: inspect previous output %q: %w", out, err)
	}

	if !outInfo.IsDir() {
		return nil // a previous non-directory output is replaced, not preserved
	}

	src := filepath.Join(out, assetDir)

	info, err := os.Stat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("site export: inspect previous assets %q: %w", src, err)
	}

	if !info.IsDir() {
		return nil
	}

	if err := copyFS(os.DirFS(src), filepath.Join(staging, assetDir)); err != nil {
		return fmt.Errorf("site export: preserve %q: %w", src, err)
	}

	return nil
}

// swapOutputDir installs staging at out. The previous tree is moved aside
// first and only removed once the new one is in place, so a rename failure
// restores it; the caller's deferred cleanup then drops the staging tree.
// This is atomic on one filesystem, but not instantaneous: for a moment out
// does not exist, which a concurrent static host can observe. A build
// artifact is replaced, not served mid-swap, so that window is acceptable.
func swapOutputDir(staging, out string) error {
	backup := staging + ".old"

	err := os.Rename(out, backup)

	movedAside := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("site export: move previous output %q aside: %w", out, err)
	}

	if err := os.Rename(staging, out); err != nil {
		if movedAside {
			if rerr := os.Rename(backup, out); rerr != nil {
				return fmt.Errorf("site export: install %q: %w (previous output kept at %q)", out, err, backup)
			}
		}

		return fmt.Errorf("site export: install %q: %w", out, err)
	}

	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("site export: remove previous output %q: %w", backup, err)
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
			return fmt.Errorf("site export: read asset %s: %w", p, err)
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
		return fmt.Errorf("site export: refusing to use %q as output directory", out)
	}

	if filepath.IsAbs(clean) && filepath.Dir(clean) == "/" && len(clean) <= 2 {
		return fmt.Errorf("site export: refusing to use %q as output directory", out)
	}

	return nil
}

// writeFile creates dir/rel and renders into it.
func writeFile(dir, rel string, fn func(io.Writer) error) error {
	full := filepath.Join(dir, filepath.FromSlash(rel))

	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil { //nolint:gosec // G301: built site files are served publicly; 0755 is intended
		return fmt.Errorf("site export: mkdir %s: %w", filepath.Dir(full), err)
	}

	f, err := os.Create(full) //nolint:gosec // G304: path is a content-derived slug under the validated output root
	if err != nil {
		return fmt.Errorf("site export: create %s: %w", full, err)
	}

	if err := fn(f); err != nil {
		_ = f.Close()

		return fmt.Errorf("site export: render %s: %w", full, err)
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("site export: close %s: %w", full, err)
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
