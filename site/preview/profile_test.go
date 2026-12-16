package preview_test

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/site/export"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/site/preview"
)

//go:embed testdata/watch
var watchFixtureFS embed.FS

//go:embed testdata/scripts
var previewScriptsFS embed.FS

func TestServe_previewAgreesWithStaticExportOnTheUnifiedProfile(t *testing.T) {
	content := filepath.Join("..", "export", "testdata", "profile")
	base, stop := startServe(t, preview.Options{
		Dir:      content,
		Addr:     freePort(t),
		ThemeDir: fixtureTheme,
	})

	served := getPage(t, base+"/guides/getting-started")
	for _, want := range []string{
		`<span id="raw-inline">html</span>`,
		`<aside class="lua-note" data-args="Greeting args">block body</aside>`,
		`<p id="lua-filter">/guides/getting-started</p>`,
		`scripted:Getting Started|ThemeScript|teal-badge|fennel-badge`,
		`<meta name="description" content="Profile parity description">`,
		`https://example.com/profile`,
	} {
		if !strings.Contains(served, want) {
			t.Errorf("served entry missing %q: %.500q", want, served)
		}
	}

	servedIndex := getPage(t, base+"/search-index.json")

	out := filepath.Join(t.TempDir(), "dist")
	if err := export.Export(context.Background(), export.Options{
		Dir:      content,
		Out:      out,
		ThemeDir: fixtureTheme,
	}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	exported := readProfileAsset(t, out, filepath.Join("guides", "getting-started", "index.html"))
	if served != exported {
		t.Errorf("served and exported entry pages differ\nserved:   %.500q\nexported: %.500q", served, exported)
	}

	exportedIndex := readProfileAsset(t, out, "search-index.json")
	if servedIndex != exportedIndex {
		t.Errorf("served and exported search indexes differ\nserved:   %q\nexported: %q", servedIndex, exportedIndex)
	}

	// API page and local OpenAPI spec artifact come from the same profile in
	// preview and static export.
	servedAPI := getPage(t, base+"/api")
	if !strings.Contains(servedAPI, `data-spec-url="/api/openapi.json"`) {
		t.Errorf("served API page missing the spec URL: %.400q", servedAPI)
	}

	if exportedAPI := readProfileAsset(t, out, filepath.Join("api", "index.html")); servedAPI != exportedAPI {
		t.Errorf("served and exported API pages differ\nserved:   %.500q\nexported: %.500q", servedAPI, exportedAPI)
	}

	servedSpec := getPage(t, base+"/api/openapi.json")
	if exportedSpec := readProfileAsset(t, out, filepath.Join("api", "openapi.json")); servedSpec != exportedSpec {
		t.Errorf("served and exported API specs differ\nserved:   %.300q\nexported: %.300q", servedSpec, exportedSpec)
	}

	if strings.TrimSpace(servedIndex) != `{"docs":[]}` {
		t.Errorf("served search-index.json = %q, want the site.toml index budget applied", servedIndex)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_appliesExplicitHooksBlocksAndScripts(t *testing.T) {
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

	scripts, err := fs.Sub(previewScriptsFS, "testdata/scripts")
	if err != nil {
		t.Fatalf("sub scripts: %v", err)
	}

	base, stop := startServe(t, preview.Options{
		Dir:      filepath.Join("..", "export", "testdata", "profile-explicit"),
		Addr:     freePort(t),
		ThemeDir: fixtureTheme,
		Hooks:    registry,
		Blocks:   blocks,
		Scripts:  scripts,
	})

	served := getPage(t, base+"/index")
	for _, want := range []string{
		`<aside class="override-script" data-args="override args">override</aside>`,
		`<span class="go-badge">go body</span>`,
		`<p id="go-filter">go</p>`,
		`<p id="lua-filter">/index</p>`,
	} {
		if !strings.Contains(served, want) {
			t.Errorf("served entry missing %q: %.500q", want, served)
		}
	}

	for _, unwanted := range []string{"default-script", "default-filter"} {
		if strings.Contains(served, unwanted) {
			t.Errorf("explicit Scripts did not replace the source default (%q present): %.400q", unwanted, served)
		}
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_watchReloadsProfileSources(t *testing.T) {
	registry := hooks.New()
	if err := hooks.AddFilter(registry, hooks.MarkdownHTML, hooks.DefaultPriority, func(html string, _ hooks.PageContext) (string, error) {
		return html + `<p id="go-watch">go</p>`, nil
	}); err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	root := t.TempDir()
	content := filepath.Join(root, "content")
	theme := filepath.Join(root, "theme")
	assets := filepath.Join(root, "assets")

	writeEmbeddedTree(t, watchFixtureFS, "testdata/watch/content", content)
	if err := copyTree(fixtureTheme, theme); err != nil {
		t.Fatalf("copy theme: %v", err)
	}

	writeFixtureFile(t, watchFixtureFS, "testdata/watch/initial/app.css", filepath.Join(assets, "app.css"))

	capture := captureLogs(t)
	addr := freePort(t)
	base, stop := startServe(t, preview.Options{Dir: content, Addr: addr, Watch: true, Hooks: registry})

	pageURL := base + "/guides/page"
	waitForBody(t, pageURL, `<aside class="watch-note">one</aside>`)
	waitForBody(t, pageURL, `<p id="watch-filter">one</p>`)
	waitForBody(t, pageURL, `<p id="go-watch">go</p>`)

	// site.toml: markdown unsafe override now renders raw HTML.
	writeFixtureFile(t, watchFixtureFS, "testdata/watch/updated/site.toml", filepath.Join(content, "site.toml"))
	waitForBody(t, pageURL, `<div id="raw-watch">raw</div>`)

	// script source: a fresh profile reloads scripts into a new registry while
	// preserving explicit caller Go hooks from the original registry.
	writeFixtureFile(t, watchFixtureFS, "testdata/watch/updated/site.lua", filepath.Join(content, "scripts", "site.lua"))
	body := waitForBody(t, pageURL, `<aside class="watch-note">two</aside>`)
	waitForBody(t, pageURL, `<p id="watch-filter">two</p>`)

	if !strings.Contains(body, `<p id="go-watch">go</p>`) {
		t.Errorf("explicit Go hook lost after script reload: %.400q", body)
	}

	// theme template: reload reparses the theme bundle.
	writeFixtureFile(t, watchFixtureFS, "testdata/watch/updated/entry.html", filepath.Join(theme, "templates", "entry.html"))
	waitForBody(t, pageURL, `<p id="theme-v2">Theme v2</p>`)

	// theme.toml tokens: reload re-resolves the theme tokens.
	writeFixtureFile(t, watchFixtureFS, "testdata/watch/updated/theme.toml", filepath.Join(theme, "theme.toml"))
	waitForBody(t, pageURL, `--hex-color-accent:#123456;`)

	// project frontend asset input: file change triggers a profile rebuild.
	before := countLogs(capture, "site: rebuilt")
	writeFixtureFile(t, watchFixtureFS, "testdata/watch/updated/asset.css", filepath.Join(assets, "app.css"))
	waitForLogCount(t, capture, "site: rebuilt", before+1)

	// theme asset input: file change triggers a profile rebuild too.
	before = countLogs(capture, "site: rebuilt")
	writeFixtureFile(t, watchFixtureFS, "testdata/watch/updated/theme-asset.css", filepath.Join(theme, "assets", "watch-asset.css"))
	waitForLogCount(t, capture, "site: rebuilt", before+1)

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

// readProfileAsset reads one file from an exported artifact.
func readProfileAsset(t *testing.T, out, rel string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(out, rel)) //nolint:gosec // G304: path is under the test's scratch output dir
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}

	return string(data)
}

// writeEmbeddedTree writes one embedded fixture directory into dst.
func writeEmbeddedTree(t *testing.T, fsys embed.FS, root, dst string) {
	t.Helper()

	err := fs.WalkDir(fsys, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}

		data, err := fsys.ReadFile(path)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}

		return os.WriteFile(target, data, 0o600) //nolint:gosec // G306: scratch fixture copy, not served
	})
	if err != nil {
		t.Fatalf("write embedded tree %s: %v", root, err)
	}
}

// writeFixtureFile copies one embedded fixture file over target.
func writeFixtureFile(t *testing.T, fsys embed.FS, fixture, target string) {
	t.Helper()

	data, err := fsys.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read fixture %s: %v", fixture, err)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(target), err)
	}

	if err := os.WriteFile(target, data, 0o600); err != nil { //nolint:gosec // G306: scratch fixture copy, not served
		t.Fatalf("write %s: %v", target, err)
	}
}

// countLogs reports how many captured log lines contain message.
func countLogs(c *logCapture, message string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	count := 0

	for _, m := range c.messages {
		if strings.Contains(m, message) {
			count++
		}
	}

	return count
}

// waitForLogCount waits until message has been logged at least want times.
func waitForLogCount(t *testing.T, c *logCapture, message string, want int) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		if countLogs(c, message) >= want {
			return
		}

		time.Sleep(25 * time.Millisecond)
	}

	t.Fatalf("log %q occurred %d times, want at least %d: %v", message, countLogs(c, message), want, c.all())
}

func TestServe_watchReloadsThemeTemplateScripts(t *testing.T) {
	dir := writeContent(t)
	script := filepath.Join(dir, "theme", "templates", "theme.lua")

	writeFixtureFile(t, watchFixtureFS, "testdata/watch/theme-scripts/v1.lua", script)

	base, stop := startServe(t, preview.Options{
		Dir:   dir,
		Addr:  freePort(t),
		Title: "Watch Theme Scripts",
		Watch: true,
	})

	waitForBody(t, base+"/", "watch-v1:Watch Theme Scripts|WatchBrand|teal-badge|fennel-badge")

	writeFixtureFile(t, watchFixtureFS, "testdata/watch/theme-scripts/v2.lua", script)
	waitForBody(t, base+"/", "watch-v2:Watch Theme Scripts|WatchBrand|teal-badge|fennel-badge")

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}
