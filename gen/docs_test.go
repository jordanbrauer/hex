package gen_test

import (
	"bytes"
	"context"
	"embed"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/gen"
)

// docsFixture is a consumer app's docs project in the collocated layout a
// docs project uses: docs/wiki/{content,theme} plus built frontend output
// under dist/wiki/assets.
const docsFixture = "testdata/app"

// docsContent is the fixture's docs source tree.
func docsContent() string {
	return filepath.Join(docsFixture, "docs", "wiki", "content")
}

//go:embed testdata/profile
var docsProfileFixture embed.FS

//go:embed testdata/api
var docsAPIFixture embed.FS

// execute runs group with args, the way a mounted command runs, and returns
// its stdout.
func execute(t *testing.T, group *cobra.Command, args ...string) string {
	t.Helper()

	var out bytes.Buffer

	group.SetArgs(args)
	group.SetOut(&out)

	if err := group.Execute(); err != nil {
		t.Fatalf("gen %s: %v", strings.Join(args, " "), err)
	}

	return out.String()
}

// readFile reads rel under root, failing when it is missing or empty.
func readFile(t *testing.T, root, rel string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // G304: path is a test-owned scratch directory or checked-in fixture
	if err != nil {
		t.Fatalf("missing %s: %v", rel, err)
	}

	if len(data) == 0 {
		t.Fatalf("%s is empty", rel)
	}

	return string(data)
}

// copyTree copies a fixture tree into dst, so a test can build inside a
// scratch app root without mutating the checked-in fixture.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()

	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}

		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}

		data, err := os.ReadFile(p) //nolint:gosec // G304: p is under a checked-in fixture directory
		if err != nil {
			return err
		}

		return os.WriteFile(target, data, 0o600) //nolint:gosec // G306: scratch fixture copy, not served
	})
	if err != nil {
		t.Fatalf("copy fixture %s: %v", src, err)
	}
}

// TestDocsCommand_buildsTheCompleteArtifact builds a fixture docs project and
// asserts every file the artifact contract promises: pages, assets, the search
// index and the link graph.
func TestDocsCommand_buildsTheCompleteArtifact(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: docsContent(), Out: out}})

	stdout := execute(t, group, "docs")

	want := []string{
		"index.html",
		"404.html",
		"guides/index.html",
		"guides/getting-started/index.html",
		"old-guides/index.html",
		"tags/index.html",
		"tag/intro/index.html",
		"lexicon/index.html",
		"stats/index.html",
		"search/index.html",
		"search-index.json",
		"graph.json",
		"assets/theme.css",
		"assets/css/app.css",
	}

	for _, rel := range want {
		readFile(t, out, rel)
	}

	for rel, texts := range map[string][]string{
		"index.html":                        {"Fixture docs", "Guides", "scripted:Fixture docs|FixtureScript|teal-badge|fennel-badge"},
		"guides/getting-started/index.html": {"Getting Started", "Install the fixture"},
		"guides/index.html":                 {"Getting Started"},
		"old-guides/index.html":             {"url=/guides/", "noindex"},
		"tag/intro/index.html":              {"Getting Started"},
		"stats/index.html":                  {"2 entries", "1 tags"},
	} {
		page := readFile(t, out, rel)
		for _, text := range texts {
			if !strings.Contains(page, text) {
				t.Errorf("%s is missing %q: %.300q", rel, text, page)
			}
		}
	}

	if index := readFile(t, out, "search-index.json"); !strings.Contains(index, `"url":"/guides/getting-started/"`) {
		t.Errorf("search-index.json has no static entry URL: %.300q", index)
	}

	if graph := readFile(t, out, "graph.json"); !strings.Contains(graph, `"slug":"/guides/getting-started"`) {
		t.Errorf("graph.json has no entry node: %.300q", graph)
	}

	for _, rel := range []string{"assets/theme.css", "assets/css/app.css"} {
		if body := readFile(t, out, rel); !strings.Contains(body, "fixture") && !strings.Contains(body, "theme-owned") {
			t.Errorf("%s is not the fixture asset: %.200q", rel, body)
		}
	}

	if !strings.Contains(stdout, out) {
		t.Errorf("gen docs report does not name the artifact directory %q:\n%s", out, stdout)
	}

	if _, err := os.Stat(filepath.Join(out, "api")); !os.IsNotExist(err) {
		t.Errorf("unconfigured gen docs wrote an api artifact directory (stat err = %v)", err)
	}

	if index := readFile(t, out, "index.html"); strings.Contains(index, `href="/api"`) {
		t.Errorf("unconfigured gen docs rendered an API nav tab: %.300q", index)
	}
}

// writeAPIDocsFixture writes the [api] site.toml and OpenAPI spec fixtures
// into a copied docs project's content tree.
func writeAPIDocsFixture(t *testing.T, content string) {
	t.Helper()

	for dst, src := range map[string]string{
		"site.toml":    "site.toml",
		"openapi.json": "openapi.json",
	} {
		data, err := docsAPIFixture.ReadFile("testdata/api/" + src)
		if err != nil {
			t.Fatalf("read API fixture %s: %v", src, err)
		}

		if err := os.WriteFile(filepath.Join(content, dst), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", dst, err)
		}
	}
}

// TestDocsCommand_emitsAPIPageAndSpecWhenConfigured proves `hex gen docs`
// exports the API page and local OpenAPI spec artifact when [api] is set.
func TestDocsCommand_emitsAPIPageAndSpecWhenConfigured(t *testing.T) {
	app := t.TempDir()
	copyTree(t, docsFixture, app)
	t.Chdir(app)

	writeAPIDocsFixture(t, filepath.Join(app, "docs", "wiki", "content"))

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{}})
	execute(t, group, "docs")

	out := filepath.Join(app, "dist", "wiki")

	page := readFile(t, out, filepath.Join("api", "index.html"))
	for _, want := range []string{
		"<h1>API</h1>",
		`data-spec-url="/api/openapi.json"`,
		`href="/assets/css/api.css"`,
		`src="/assets/js/api.js"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("api/index.html missing %q: %.500q", want, page)
		}
	}

	for _, unwanted := range []string{"cdn.", "unpkg.com", "jsdelivr"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("api/index.html relies on a CDN %q: %.400q", unwanted, page)
		}
	}

	if spec := readFile(t, out, filepath.Join("api", "openapi.json")); !strings.Contains(spec, "Fixture API") {
		t.Errorf("api/openapi.json = %.300q, want the configured spec", spec)
	}

	if index := readFile(t, out, "index.html"); !strings.Contains(index, `href="/api"`) {
		t.Errorf("configured docs index missing the API tab: %.300q", index)
	}
}

// TestDocsCommand_serveServesAPIPageAndSpec proves preview serves the same API
// page and spec artifact the static build emits.
func TestDocsCommand_serveServesAPIPageAndSpec(t *testing.T) {
	app := t.TempDir()
	copyTree(t, docsFixture, app)

	content := filepath.Join(app, "docs", "wiki", "content")
	writeAPIDocsFixture(t, content)

	addr := freePort(t)

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: content}})
	group.SetArgs([]string{"docs", "--serve", "--addr", addr})

	stop := startDocs(t, group)

	waitForBody(t, "http://"+addr+"/api", `data-spec-url="/api/openapi.json"`)

	resp, err := http.Get("http://" + addr + "/api/openapi.json") //nolint:bodyclose,gosec // closed below; URL is the local preview the test just started
	if err != nil {
		t.Fatalf("GET /api/openapi.json: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read /api/openapi.json: %v", err)
	}

	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Fixture API") {
		t.Errorf("GET /api/openapi.json = %d %.300q, want the configured spec", resp.StatusCode, body)
	}

	if err := stop(); err != nil {
		t.Errorf("gen docs --serve returned error: %v", err)
	}
}

// TestDocsCommand_defaultsToTheAppDocsLayout proves the zero-option command
// reads docs/wiki/content and writes dist/wiki, the app layout a generated
// project uses, and that the prebuilt frontend under dist/wiki/assets survives
// the swap.
func TestDocsCommand_defaultsToTheAppDocsLayout(t *testing.T) {
	app := t.TempDir()
	copyTree(t, docsFixture, app)
	t.Chdir(app)

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{}})

	execute(t, group, "docs")

	out := filepath.Join(app, "dist", "wiki")

	if index := readFile(t, out, "index.html"); !strings.Contains(index, "Fixture docs") {
		t.Errorf("default build did not render the docs source: %.300q", index)
	}

	if css := readFile(t, out, "assets/css/app.css"); !strings.Contains(css, "--fixture-accent") {
		t.Errorf("default build lost the preserved frontend asset: %.300q", css)
	}

	if _, err := os.Stat(filepath.Join(out, "assets", "theme.css")); err != nil {
		t.Errorf("default build did not copy the theme asset: %v", err)
	}
}

// TestDocsCommand_honoursTheOutFlag proves --out overrides DocsOptions.Out.
func TestDocsCommand_honoursTheOutFlag(t *testing.T) {
	defaultOut := filepath.Join(t.TempDir(), "default")
	overrideOut := filepath.Join(t.TempDir(), "override")

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: docsContent(), Out: defaultOut}})

	execute(t, group, "docs", "--out", overrideOut)

	readFile(t, overrideOut, "index.html")

	if _, err := os.Stat(defaultOut); !os.IsNotExist(err) {
		t.Errorf("--out did not override DocsOptions.Out (stat err = %v)", err)
	}
}

// TestDocsCommand_reportsAMissingDocsSource keeps the failure actionable: the
// error names gen docs and the missing content directory.
func TestDocsCommand_reportsAMissingDocsSource(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "no-such-docs")
	outDir := filepath.Join(t.TempDir(), "dist")

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: dir, Out: outDir}})

	var out bytes.Buffer

	group.SetArgs([]string{"docs"})
	group.SetOut(&out)

	err := group.Execute()
	if err == nil {
		t.Fatal("gen docs succeeded without a docs source")
	}

	for _, want := range []string{"gen docs", dir} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}

	if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
		t.Errorf("failed gen docs left an artifact behind (stat err = %v)", statErr)
	}
}

// TestDocsCommand_passesThroughTheAppSiteOverrides proves the wiring options
// reach the shared exporter: an explicit title and frontend directory win over
// the fixture's site.toml, so an app can point the command at its own layout.
func TestDocsCommand_passesThroughTheAppSiteOverrides(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{
		Dir:       docsContent(),
		Out:       out,
		Title:     "Wired docs",
		ThemeDir:  filepath.Join(docsFixture, "docs", "wiki", "theme"),
		AssetsDir: filepath.Join("testdata", "frontend"),
	}})

	execute(t, group, "docs")

	index := readFile(t, out, "index.html")
	for _, want := range []string{"Wired docs"} {
		if !strings.Contains(index, want) {
			t.Errorf("index.html is missing the wired title %q: %.300q", want, index)
		}
	}

	if strings.Contains(index, "Fixture docs") {
		t.Errorf("index.html still uses the site.toml title: %.300q", index)
	}

	if css := readFile(t, out, "assets/css/wired.css"); !strings.Contains(css, "--wired-accent") {
		t.Errorf("wired frontend was not copied: %.200q", css)
	}

	if _, err := os.Stat(filepath.Join(out, "assets", "css", "app.css")); !os.IsNotExist(err) {
		t.Errorf("site.toml frontend was copied despite the wired AssetsDir (stat err = %v)", err)
	}
}

// TestNew_mountsDocsOnlyWhenConfigured proves the docs subcommand is opt-in:
// manpage/Lua apps keep their two-command group, and a configured app mounts a
// visible docs command with the agreed default output.
func TestNew_mountsDocsOnlyWhenConfigured(t *testing.T) {
	if findChild(gen.New(appOptions(t, false)), "docs") != nil {
		t.Error("gen mounts docs without DocsOptions")
	}

	o := appOptions(t, false)
	o.Docs = &gen.DocsOptions{Dir: docsContent(), Out: t.TempDir()}

	group := gen.New(o)

	sub := findChild(group, "docs")
	if sub == nil {
		t.Fatal("gen has no docs subcommand with DocsOptions set")
	}

	if sub.Hidden {
		t.Error("gen docs is hidden; a consumer app mounts the group visible")
	}

	if !strings.Contains(group.Long, "documentation site artifact") {
		t.Errorf("gen group Long does not describe the docs artifact:\n%s", group.Long)
	}

	// An unset Out takes the app-facing default; an explicit one becomes the
	// flag default, so --out always shows the directory it will replace.
	unset := findChild(gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: docsContent()}}), "docs")

	flag := unset.Flags().Lookup("out")
	if flag == nil || flag.DefValue != gen.DefaultDocsOut {
		t.Errorf("gen docs --out default = %v, want %q", flag, gen.DefaultDocsOut)
	}

	if flag := sub.Flags().Lookup("out"); flag == nil || flag.DefValue != o.Docs.Out {
		t.Errorf("gen docs --out default = %v, want DocsOptions.Out %q", flag, o.Docs.Out)
	}

	root := appRoot()
	root.AddCommand(group)

	page, err := gen.RenderManpage(root, o.Man.Intro, o.Man.Footer)
	if err != nil {
		t.Fatalf("RenderManpage: %v", err)
	}

	if !strings.Contains(page, "## acme gen docs") {
		t.Error("visible gen docs is missing from the generated manpage")
	}
}

// TestNew_hidesDocsWithTheHexGroup proves the hex CLI's hidden mount keeps the
// docs command out of help and out of hex(1), like gen man and gen lua.
func TestNew_hidesDocsWithTheHexGroup(t *testing.T) {
	o := appOptions(t, true)
	o.Docs = &gen.DocsOptions{Dir: docsContent(), Out: t.TempDir()}

	group := gen.New(o)

	sub := findChild(group, "docs")
	if sub == nil {
		t.Fatal("hidden gen group has no docs subcommand")
	}

	if !sub.Hidden {
		t.Error("gen docs is visible inside the hidden hex group")
	}

	root := appRoot()
	root.AddCommand(group)

	page, err := gen.RenderManpage(root, o.Man.Intro, o.Man.Footer)
	if err != nil {
		t.Fatalf("RenderManpage: %v", err)
	}

	if strings.Contains(page, "gen docs") {
		t.Error("hidden gen docs leaked into the generated manpage")
	}
}

// TestNew_luaOnlyOmitsDocs keeps the Lua-only app mount narrow even when a
// caller leaves DocsOptions set.
func TestNew_luaOnlyOmitsDocs(t *testing.T) {
	group := gen.New(gen.Options{
		LuaOnly: true,
		Lua:     gen.LuaOptions{Entries: appCatalog(), OutDir: t.TempDir()},
		Docs:    &gen.DocsOptions{Dir: docsContent(), Out: t.TempDir()},
	})

	if findChild(group, "docs") != nil {
		t.Error("the lua-only group mounts gen docs")
	}

	if names := childNames(group); !slices.Equal(names, []string{"lua"}) {
		t.Errorf("lua-only group commands = %v, want [lua]", names)
	}
}

// childNames lists cmd's direct subcommand names.
func childNames(cmd *cobra.Command) []string {
	names := make([]string, 0, len(cmd.Commands()))
	for _, c := range cmd.Commands() {
		names = append(names, c.Name())
	}

	slices.Sort(names)

	return names
}

// TestNew_mountsTheDocsPreviewFlags proves the docs subcommand exposes the
// artifact flags plus the live-preview flags, with the agreed defaults: the
// configured docs tree and output, and the conventional :8080 address.
func TestNew_mountsTheDocsPreviewFlags(t *testing.T) {
	docs := &gen.DocsOptions{Dir: docsContent(), Out: filepath.Join(t.TempDir(), "dist")}
	sub := findChild(gen.New(gen.Options{Docs: docs}), "docs")

	if sub == nil {
		t.Fatal("gen has no docs subcommand")
	}

	for flag, want := range map[string]string{
		"dir":   docs.Dir,
		"out":   docs.Out,
		"watch": "false",
		"serve": "false",
		"dev":   "false",
		"mcp":   "false",
		"addr":  ":8080",
	} {
		f := sub.Flags().Lookup(flag)
		if f == nil {
			t.Errorf("gen docs has no --%s flag", flag)

			continue
		}

		if f.DefValue != want {
			t.Errorf("gen docs --%s default = %q, want %q", flag, f.DefValue, want)
		}
	}

	// With no configured docs tree, --dir still shows the app-facing default.
	unset := findChild(gen.New(gen.Options{Docs: &gen.DocsOptions{}}), "docs")
	if flag := unset.Flags().Lookup("dir"); flag == nil || flag.DefValue != gen.DefaultDocsDir {
		t.Errorf("gen docs --dir default = %v, want %q", flag, gen.DefaultDocsDir)
	}
}

// TestDocsCommand_honoursTheDirFlag proves --dir points the artifact build at
// another project's docs tree, the way the retired `hex site build [dir]`
// argument did.
func TestDocsCommand_honoursTheDirFlag(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: filepath.Join(t.TempDir(), "no-such-docs")}})

	execute(t, group, "docs", "--dir", docsContent(), "--out", out)

	if index := readFile(t, out, "index.html"); !strings.Contains(index, "Fixture docs") {
		t.Errorf("--dir did not override the docs source: %.300q", index)
	}
}

// TestDocsCommand_serveOnlyFlagsRequireServe keeps the flag contract honest:
// the preview flags do nothing in artifact mode, so passing one without
// --serve is an error instead of a silent no-op.
func TestDocsCommand_serveOnlyFlagsRequireServe(t *testing.T) {
	for _, flag := range []string{"--watch", "--dev", "--mcp", "--addr=:9090"} {
		t.Run(flag, func(t *testing.T) {
			group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: docsContent(), Out: filepath.Join(t.TempDir(), "dist")}})

			var out bytes.Buffer

			group.SetArgs([]string{"docs", flag})
			group.SetOut(&out)
			group.SetErr(&out)

			err := group.Execute()
			if err == nil || !strings.Contains(err.Error(), "requires --serve") {
				t.Fatalf("gen docs %s = %v, want a --serve requirement", flag, err)
			}
		})
	}
}

// TestDocsCommand_serveServesTheDocsSource proves --serve boots the preview
// kernel for the configured docs source and writes no artifact: --out is
// ignored, so serving can never overwrite a release artifact by accident.
func TestDocsCommand_serveServesTheDocsSource(t *testing.T) {
	addr := freePort(t)
	out := filepath.Join(t.TempDir(), "dist")

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: docsContent(), Out: out}})
	group.SetArgs([]string{"docs", "--serve", "--addr", addr, "--title", "Fixture preview"})

	stop := startDocs(t, group)
	base := "http://" + addr

	waitForBody(t, base+"/", "Fixture preview")
	waitForBody(t, base+"/", "scripted:Fixture preview|FixtureScript|teal-badge|fennel-badge")
	waitForBody(t, base+"/", "Guides")
	waitForBody(t, base+"/guides/getting-started", "Install the fixture")

	if err := stop(); err != nil {
		t.Errorf("gen docs --serve returned error: %v", err)
	}

	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("gen docs --serve wrote the artifact (stat err = %v)", err)
	}
}

// TestDocsCommand_serveWatchRebuildsOnContentChange proves --serve --watch
// rebuilds the live site when a content file changes, without a restart.
func TestDocsCommand_serveWatchRebuildsOnContentChange(t *testing.T) {
	app := t.TempDir()
	copyTree(t, docsFixture, app)

	content := filepath.Join(app, "docs", "wiki", "content")
	addr := freePort(t)

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: content}})
	group.SetArgs([]string{"docs", "--serve", "--watch", "--addr", addr})

	stop := startDocs(t, group)
	url := "http://" + addr + "/guides/getting-started"

	waitForBody(t, url, "Install the fixture")

	body := "---\ntitle: Getting Started\ntags: [intro]\n---\n\n# Getting Started\n\nEdited while the preview was serving.\n"
	if err := os.WriteFile(filepath.Join(content, "guides", "getting-started.md"), []byte(body), 0o600); err != nil { //nolint:gosec // G306: scratch fixture copy, not served
		t.Fatalf("rewrite entry: %v", err)
	}

	waitForBody(t, url, "Edited while the preview was serving.")

	if err := stop(); err != nil {
		t.Errorf("gen docs --serve --watch returned error: %v", err)
	}
}

// TestDocsCommand_serveDevTurnsWatchingOn proves --dev maps to the retired
// `hex site serve --dev` behaviour: watching is on unless --watch was chosen
// explicitly, so editing content rebuilds without a --watch flag.
func TestDocsCommand_serveDevTurnsWatchingOn(t *testing.T) {
	app := t.TempDir()
	copyTree(t, docsFixture, app)

	content := filepath.Join(app, "docs", "wiki", "content")
	addr := freePort(t)

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: content}})
	group.SetArgs([]string{"docs", "--serve", "--dev", "--addr", addr})

	stop := startDocs(t, group)
	url := "http://" + addr + "/guides/getting-started"

	waitForBody(t, url, "Install the fixture")

	body := "---\ntitle: Getting Started\ntags: [intro]\n---\n\n# Getting Started\n\nWatching because dev mode was requested.\n"
	if err := os.WriteFile(filepath.Join(content, "guides", "getting-started.md"), []byte(body), 0o600); err != nil { //nolint:gosec // G306: scratch fixture copy, not served
		t.Fatalf("rewrite entry: %v", err)
	}

	waitForBody(t, url, "Watching because dev mode was requested.")

	if err := stop(); err != nil {
		t.Errorf("gen docs --serve --dev returned error: %v", err)
	}
}

// TestDocsCommand_serveWatchFalseDisablesWatching proves an explicit
// --watch=false wins over --dev's watch default: the preview boots without the
// content watcher, so an edit cannot rebuild the served site.
func TestDocsCommand_serveWatchFalseDisablesWatching(t *testing.T) {
	sink := captureLogs(t)
	addr := freePort(t)

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{Dir: docsContent()}})
	group.SetArgs([]string{"docs", "--serve", "--dev", "--watch=false", "--addr", addr, "--title", "No watch"})

	stop := startDocs(t, group)

	waitForBody(t, "http://"+addr+"/", "No watch")

	if sink.has("site: watching for content changes") {
		t.Error("--dev --watch=false started the content watcher")
	}

	if err := stop(); err != nil {
		t.Errorf("gen docs --serve --dev --watch=false returned error: %v", err)
	}
}

// TestDocsCommand_appliesProfileScriptsFromTheDocsSource proves the CLI path
// constructs the same unified docs profile as library export: Lua blocks and
// filters in the content tree shape the artifact with no extra flags.
func TestDocsCommand_appliesProfileScriptsFromTheDocsSource(t *testing.T) {
	app := t.TempDir()
	copyTree(t, docsFixture, app)
	t.Chdir(app)

	content := filepath.Join(app, "docs", "wiki", "content")

	for fixture, target := range map[string]string{
		"testdata/profile/apply.lua": filepath.Join(content, "scripts", "apply.lua"),
		"testdata/profile/extra.md":  filepath.Join(content, "guides", "extra.md"),
	} {
		data, err := docsProfileFixture.ReadFile(fixture)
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

	group := gen.New(gen.Options{Docs: &gen.DocsOptions{}})
	execute(t, group, "docs")

	page := readFile(t, filepath.Join(app, "dist", "wiki"), filepath.Join("guides", "extra", "index.html"))
	for _, want := range []string{
		`<aside class="cli-note">cli args</aside>`,
		`<p id="cli-filter">/guides/extra</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("gen docs artifact missing %q: %.400q", want, page)
		}
	}
}

// startDocs runs the gen group with its prepared args on a cancellable context
// and returns a stop function that cancels it and waits for the command to
// return.
func startDocs(t *testing.T, group *cobra.Command) func() error {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	errCh := make(chan error, 1)

	go func() { errCh <- group.ExecuteContext(ctx) }()

	return func() error {
		cancel()

		select {
		case err := <-errCh:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("gen docs did not shut down after context cancel")

			return nil
		}
	}
}

// freePort reserves and releases a local port, yielding an address the preview
// server can bind.
func freePort(t *testing.T) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}

	addr := l.Addr().String()
	_ = l.Close()

	return addr
}

// captureLogs records slog messages for the rest of the test, so a command
// test can assert which preview lifecycle lines were emitted.
func captureLogs(t *testing.T) *logSink {
	t.Helper()

	sink := &logSink{}
	previous := slog.Default()

	slog.SetDefault(slog.New(sink))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return sink
}

// logSink is a minimal slog.Handler that keeps the recorded messages.
type logSink struct {
	mu       sync.Mutex
	messages []string
}

func (s *logSink) Enabled(context.Context, slog.Level) bool { return true }

func (s *logSink) Handle(_ context.Context, r slog.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.messages = append(s.messages, r.Message)

	return nil
}

func (s *logSink) WithAttrs([]slog.Attr) slog.Handler { return s }

func (s *logSink) WithGroup(string) slog.Handler { return s }

// has reports whether a recorded message contains message.
func (s *logSink) has(message string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, m := range s.messages {
		if strings.Contains(m, message) {
			return true
		}
	}

	return false
}

// waitForBody polls url until its body contains want or the deadline passes.
func waitForBody(t *testing.T, url, want string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	var last string

	for time.Now().Before(deadline) {
		resp, err := http.Get(url) //nolint:bodyclose,gosec // closed below; URL is the local preview the test just started
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()

			last = string(body)

			if resp.StatusCode == http.StatusOK && strings.Contains(last, want) {
				return
			}
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("%s never contained %q (last body: %.300q)", url, want, last)
}
