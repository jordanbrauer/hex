package build_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/wiki/build"
)

// fixtureTheme is the shared test theme (copied from the former default
// theme; the engine ships none).
const fixtureTheme = "../testdata/theme"

// writeContent builds a small content tree in a temp dir.
func writeContent(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	files := map[string]string{
		"index.md":                  "---\ntitle: Home\n---\n\nWelcome. See [[Getting Started]].\n",
		"guides/getting-started.md": "---\ntitle: Getting Started\ntags: [intro]\n---\n\n# Getting Started\n\nBack to [[Home]].\n",
	}

	for name, body := range files {
		p := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

func TestExport_writesEveryRouteAsStaticFiles(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, Title: "Test Docs", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	read := func(rel string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}

		return string(data)
	}

	// Pages, sections and the entry itself.
	if html := read("index.html"); !strings.Contains(html, "Test Docs") || !strings.Contains(html, "Guides") {
		t.Errorf("index.html missing title/section: %.200q", html)
	}

	if html := read("guides/getting-started/index.html"); !strings.Contains(html, "Getting Started") ||
		!strings.Contains(html, "Linked from") {
		t.Errorf("entry page missing content: %.200q", html)
	}

	if html := read("guides/index.html"); !strings.Contains(html, "Getting Started") {
		t.Errorf("section page missing entry: %.200q", html)
	}

	// Auxiliary routes.
	for _, rel := range []string{
		"tags/index.html",
		"tag/intro/index.html",
		"lexicon/index.html",
		"404.html",
	} {
		if body := read(rel); body == "" {
			t.Errorf("%s is empty", rel)
		}
	}

	// Search: index JSON + a client-side search page referencing it.
	if body := read("search-index.json"); !strings.Contains(body, `"url":"/guides/getting-started/"`) {
		t.Errorf("search-index.json missing entry with a static URL: %.200q", body)
	}

	if page := read("search/index.html"); !strings.Contains(page, "search-index.json") {
		t.Error("static search page does not reference the search index")
	}

	// The command palette markup ships regardless of the built bundle.
	page := read("index.html")

	for _, want := range []string{"data-search-dialog", "data-search-input", "data-theme-toggle"} {
		if !strings.Contains(page, want) {
			t.Errorf("built page missing %q", want)
		}
	}

	// Theme static assets are copied as-is (the project's own build owns
	// hashing for its frontend bundle).
	if _, err := os.Stat(filepath.Join(out, "assets", "chroma.css")); err != nil {
		t.Errorf("theme asset chroma.css not exported: %v", err)
	}

	// Entry pages carry the TOC hook for the scroll-spy widget.
	if entry := read("guides/getting-started/index.html"); !strings.Contains(entry, "data-toc") {
		t.Error("entry page missing the TOC scroll-spy hook")
	}
}

func TestExport_replacesTheOutputDirectory(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stale := filepath.Join(out, "stale.html")

	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatalf("write stale: %v", err)
	}

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale output survived the rebuild, want the directory wiped")
	}
}

func TestExport_refusesDangerousOutputDirs(t *testing.T) {
	content := writeContent(t)

	for _, out := range []string{".", "..", "/"} {
		if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme}); err == nil ||
			!strings.Contains(err.Error(), "refusing") {
			t.Errorf("Export(out=%q) = %v, want refusal", out, err)
		}
	}
}

func TestExport_rejectsMissingContentDirectory(t *testing.T) {
	err := build.Export(context.Background(), build.Options{Dir: filepath.Join(os.TempDir(), "no-such-wiki-content"), Out: filepath.Join(t.TempDir(), "dist"), ThemeDir: fixtureTheme})
	if err == nil || !strings.Contains(err.Error(), "content directory") {
		t.Fatalf("Export with missing dir = %v, want content-directory error", err)
	}
}

func TestExport_readsTheContentWikiToml(t *testing.T) {
	content := writeContent(t)

	if err := os.WriteFile(filepath.Join(content, "wiki.toml"), []byte(`
[site]
title = "Configured Title"
description = "From wiki.toml"

[[sections]]
name = "guides"
prefix = "/guides/"
title = "Handbooks"
`), 0o644); err != nil {
		t.Fatalf("write wiki.toml: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	index, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatalf("index: %v", err)
	}

	if !strings.Contains(string(index), "<title>Configured Title</title>") {
		t.Errorf("title not taken from wiki.toml: %.200q", index)
	}

	if !strings.Contains(string(index), "Handbooks") {
		t.Errorf("section title from wiki.toml missing: %.300q", index)
	}

	if _, err := os.Stat(filepath.Join(out, "guides", "index.html")); err != nil {
		t.Errorf("configured section page missing: %v", err)
	}
}

func TestExport_appliesAThemeDirectoryOverlay(t *testing.T) {
	content := writeContent(t)

	themeDir := t.TempDir()

	// The engine ships no theme, so start from the fixture theme and
	// overlay brand changes on disk.
	if err := copyTree(fixtureTheme, themeDir); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	if err := os.WriteFile(filepath.Join(themeDir, "theme.toml"), []byte(`
[theme]
name = "brand"

[tokens]
color-accent = "#ff0066"
`), 0o644); err != nil {
		t.Fatalf("theme.toml: %v", err)
	}

	// Override the index template to prove template overlay works too.
	if err := os.WriteFile(filepath.Join(themeDir, "templates", "index.html"), []byte(
		`{{define "index"}}{{template "partials/header" .}}<p id="brand">BRAND INDEX</p>{{template "partials/footer" .}}{{end}}`,
	), 0o644); err != nil {
		t.Fatalf("index template: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, ThemeDir: themeDir}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	index, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatalf("index: %v", err)
	}

	if !strings.Contains(string(index), `id="brand"`) {
		t.Errorf("brand template override not applied: %.200q", index)
	}

	if !strings.Contains(string(index), "--wiki-color-accent:#ff0066;") {
		t.Errorf("brand tokens not applied: %.300q", index)
	}
}

// TestExport_exampleSiteBuilds builds examples/wiki — the canonical demo —
// so the example cannot silently drift from the engine.
func TestExport_exampleSiteBuilds(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	content := filepath.Join(root, "examples", "wiki", "content")
	themeDir := filepath.Join(root, "examples", "wiki", "theme")

	if _, err := os.Stat(content); err != nil {
		t.Skipf("example site not found: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, ThemeDir: themeDir}); err != nil {
		t.Fatalf("Export(example): %v", err)
	}

	read := func(rel string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}

		return string(data)
	}

	index := read("index.html")

	for _, want := range []string{
		"<title>hex wiki demo</title>", // site identity from wiki.toml
		"◆ hex wiki demo",              // brand header override
		"--wiki-color-accent:#5b21b6;", // brand token
		"Guides",                       // configured section title
	} {
		if !strings.Contains(index, want) {
			t.Errorf("example index missing %q", want)
		}
	}

	// Content features survive the pipeline.
	entry := read("guides/getting-started/index.html")
	for _, want := range []string{`class="infobox `, `class="callout callout--tip"`, `href="/guides/theming"`} {
		if !strings.Contains(entry, want) {
			t.Errorf("example entry missing %q", want)
		}
	}

	// Entry pages carry a Home › Section › Page breadcrumb trail built from
	// the view data the renderer already passes (.Entry.Section + .Entry).
	trail := breadcrumb(t, entry)
	for _, want := range []string{
		`href="/">Home</a>`,
		`href="/guides/">Guides</a>`,
		`<li aria-current="page" class="text-text">Getting Started</li>`,
	} {
		if !strings.Contains(trail, want) {
			t.Errorf("example entry breadcrumb missing %q", want)
		}
	}

	if got := strings.Count(trail, `aria-hidden="true">›</li>`); got != 2 {
		t.Errorf("example entry breadcrumb separators = %d, want 2 (Home › Guides › page)", got)
	}

	// Section and tag pages render their own shorter trails from .Section and
	// .Tag.
	if section := breadcrumb(t, read("guides/index.html")); !strings.Contains(section, `<li aria-current="page" class="text-text">Guides</li>`) {
		t.Error("example section page missing the Home › Guides breadcrumb trail")
	}

	tag := breadcrumb(t, read("tag/guides/index.html"))
	for _, want := range []string{`href="/tags">Tags</a>`, `<li aria-current="page" class="text-text">guides</li>`} {
		if !strings.Contains(tag, want) {
			t.Errorf("example tag page breadcrumb missing %q", want)
		}
	}

	// A page in the root fallback section has no section page of its own, so
	// the trail still names the section but renders it as plain text.
	topLevel := breadcrumb(t, read("welcome/index.html"))
	for _, want := range []string{
		`<li class="text-muted">Reference</li>`,
		`<li aria-current="page" class="text-text">Welcome</li>`,
	} {
		if !strings.Contains(topLevel, want) {
			t.Errorf("example root-level entry breadcrumb missing %q", want)
		}
	}

	if expired := read("concepts/service-provider/index.html"); !strings.Contains(expired, "verify--expired") {
		t.Error("expired verification pill missing on the service-provider entry")
	}
}

// breadcrumb returns the built page's breadcrumb nav block, so assertions
// target the trail itself rather than the same links in the site header.
func breadcrumb(t *testing.T, page string) string {
	t.Helper()

	const open = `<nav aria-label="Breadcrumb"`

	start := strings.Index(page, open)
	if start < 0 {
		t.Fatal("page has no breadcrumb trail")
	}

	end := strings.Index(page[start:], "</nav>")
	if end < 0 {
		t.Fatal("page breadcrumb trail is not closed")
	}

	return page[start : start+end+len("</nav>")]
}

// copyTree copies a directory tree (fixture themes into temp dirs).
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}

		target := filepath.Join(dst, rel)

		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}

		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}

		return os.WriteFile(target, data, 0o644)
	})
}
