package build_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/wiki/build"
)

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

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, Title: "Test Docs"}); err != nil {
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

	// The command palette ships in the output: dialog markup, the script
	// tags, and the vendored search engine.
	page := read("index.html")

	for _, want := range []string{"data-search-dialog", "vendor/flexsearch.bundle.", "/assets/search.", "/assets/widgets.", "data-theme-toggle"} {
		if !strings.Contains(page, want) {
			t.Errorf("built page missing %q", want)
		}
	}

	// Assets are hashed and copied.
	entries, err := os.ReadDir(filepath.Join(out, "assets"))
	if err != nil {
		t.Fatalf("assets: %v", err)
	}

	hashed := false

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "theme.") && strings.HasSuffix(e.Name(), ".css") && e.Name() != "theme.css" {
			hashed = true
		}
	}

	if !hashed {
		t.Errorf("assets not hashed: %v", entries)
	}

	// Rendered pages reference the hashed asset name.
	if html := read("index.html"); strings.Contains(html, `href="/assets/theme.css"`) {
		t.Error("index.html references the unhashed asset name")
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

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, Title: "T"}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale output survived the rebuild, want the directory wiped")
	}
}

func TestExport_refusesDangerousOutputDirs(t *testing.T) {
	content := writeContent(t)

	for _, out := range []string{".", "..", "/"} {
		if err := build.Export(context.Background(), build.Options{Dir: content, Out: out, Title: "T"}); err == nil ||
			!strings.Contains(err.Error(), "refusing") {
			t.Errorf("Export(out=%q) = %v, want refusal", out, err)
		}
	}
}

func TestExport_rejectsMissingContentDirectory(t *testing.T) {
	err := build.Export(context.Background(), build.Options{Dir: filepath.Join(os.TempDir(), "no-such-wiki-content"), Out: filepath.Join(t.TempDir(), "dist")})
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

	if err := build.Export(context.Background(), build.Options{Dir: content, Out: out}); err != nil {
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

	if err := os.MkdirAll(filepath.Join(themeDir, "templates"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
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
	for _, want := range []string{`class="infobox"`, `class="callout callout--tip"`, `href="/guides/theming"`} {
		if !strings.Contains(entry, want) {
			t.Errorf("example entry missing %q", want)
		}
	}

	if expired := read("concepts/service-provider/index.html"); !strings.Contains(expired, "verify--expired") {
		t.Error("expired verification pill missing on the service-provider entry")
	}
}
