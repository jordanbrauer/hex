package gen_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
		"index.html":                        {"Fixture docs", "Guides"},
		"guides/getting-started/index.html": {"Getting Started", "Install the fixture"},
		"guides/index.html":                 {"Getting Started"},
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
