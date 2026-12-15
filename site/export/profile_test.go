package export_test

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site/export"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
)

//go:embed testdata/profile
var profileFixtureFS embed.FS

//go:embed testdata/scripts
var profileScriptsFS embed.FS

func TestExport_appliesTheUnifiedProfileScriptsHooksAndSiteToml(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{
		Dir:      filepath.Join("testdata", "profile"),
		Out:      out,
		ThemeDir: fixtureTheme,
	}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	entry := readAsset(t, out, filepath.Join("guides", "getting-started", "index.html"))
	for _, want := range []string{
		`<span id="raw-inline">html</span>`,
		`<aside class="lua-note" data-args="Greeting args">block body</aside>`,
		`<p id="lua-filter">/guides/getting-started</p>`,
		`scripted:Getting Started|ThemeScript|teal-badge|fennel-badge`,
	} {
		if !strings.Contains(entry, want) {
			t.Errorf("exported entry missing %q: %.500q", want, entry)
		}
	}

	err := filepath.WalkDir(out, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			return nil
		}

		switch filepath.Ext(path) {
		case ".lua", ".tl", ".fnl":
			t.Errorf("theme template script %s was exported into the site artifact", path)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk exported artifact: %v", err)
	}

	if strings.Contains(entry, ":::") {
		t.Errorf("exported entry leaked block fences: %.300q", entry)
	}

	index := readAsset(t, out, "index.html")
	for _, want := range []string{"Profile parity description", "https://example.com/profile"} {
		if !strings.Contains(index, want) {
			t.Errorf("exported index missing site.toml identity %q: %.300q", want, index)
		}
	}

	// site.toml [search] index_budget = 1 excludes every document.
	if got := readAsset(t, out, "search-index.json"); strings.TrimSpace(got) != `{"docs":[]}` {
		t.Errorf("search-index.json = %q, want the site.toml index budget applied", got)
	}
}

func TestExport_appliesExplicitHooksBlocksAndScripts(t *testing.T) {
	registry := hooks.New()
	if err := hooks.AddFilter(registry, hooks.MarkdownHTML, hooks.DefaultPriority, func(html string, _ hooks.PageContext) (string, error) {
		return html + `<p id="go-filter">go</p>`, nil
	}); err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	blocks := lua.NewBlocks()
	blocks.Register("badge", func(ctx lua.BlockContext) (string, error) {
		return `<span class="go-badge">` + ctx.Body + `</span>`, nil
	})

	scripts, err := fs.Sub(profileScriptsFS, "testdata/scripts")
	if err != nil {
		t.Fatalf("sub scripts: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{
		Dir:      filepath.Join("testdata", "profile-explicit"),
		Out:      out,
		ThemeDir: fixtureTheme,
		Hooks:    registry,
		Blocks:   blocks,
		Scripts:  scripts,
	}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	entry := readAsset(t, out, filepath.Join("index", "index.html"))
	for _, want := range []string{
		`<aside class="override-script" data-args="override args">override</aside>`,
		`<span class="go-badge">go body</span>`,
		`<p id="go-filter">go</p>`,
		`<p id="lua-filter">/index</p>`,
	} {
		if !strings.Contains(entry, want) {
			t.Errorf("exported entry missing %q: %.500q", want, entry)
		}
	}

	for _, unwanted := range []string{"default-script", "default-filter"} {
		if strings.Contains(entry, unwanted) {
			t.Errorf("explicit Scripts did not replace the source default (%q present): %.400q", unwanted, entry)
		}
	}
}

func TestExport_acceptsAFilesystemSource(t *testing.T) {
	source, err := fs.Sub(profileFixtureFS, "testdata/profile")
	if err != nil {
		t.Fatalf("sub profile source: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{
		Source:   source,
		Out:      out,
		ThemeDir: fixtureTheme,
	}); err != nil {
		t.Fatalf("Export with fs.FS source: %v", err)
	}

	entry := readAsset(t, out, filepath.Join("guides", "getting-started", "index.html"))
	if !strings.Contains(entry, `<aside class="lua-note" data-args="Greeting args">block body</aside>`) {
		t.Errorf("fs.FS export lost script blocks: %.400q", entry)
	}

	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Errorf("fs.FS export missing index.html: %v", err)
	}
}
