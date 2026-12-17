package export_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site/export"
)

// fixtureTheme is the shared test theme (copied from the former default
// theme; the engine ships none).
const fixtureTheme = "testdata/theme"

var (
	searchFieldsDeclRE  = regexp.MustCompile(`const FIELDS = \[([^\]]*)\]`)
	searchFieldNameRE   = regexp.MustCompile(`'([^']+)'`)
	legacySearchFieldRE = regexp.MustCompile(`\bd\.[tdsxg]\b`)
)

// writeContent builds a small content tree in a temp dir.
func writeContent(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	files := map[string]string{
		"index.md":                  "---\ntitle: Home\n---\n\nWelcome. See [[Getting Started]] or [the stats page](/stats).\n",
		"guides/getting-started.md": "---\ntitle: Getting Started\ntags: [intro]\n---\n\n# Getting Started\n\nBack to [[Home]].\n",
	}

	for name, body := range files {
		p := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

func TestExport_writesEveryRouteAsStaticFiles(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "Test Docs", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	read := func(rel string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(out, rel)) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}

		return string(data)
	}

	// Pages, sections and the entry itself.
	if html := read("index.html"); !strings.Contains(html, "Test Docs") || !strings.Contains(html, "Guides") {
		t.Errorf("index.html missing title/section: %.200q", html)
	}

	// Root-relative route links pass through the markdown pipeline untouched
	// and resolve against the exported directory-style pages.
	if html := read("index/index.html"); !strings.Contains(html, `href="/stats"`) {
		t.Errorf("Home entry lost the /stats link: %.300q", html)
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
		"stats/index.html",
		"404.html",
	} {
		if body := read(rel); body == "" {
			t.Errorf("%s is empty", rel)
		}
	}

	// The stats page is the complete corpus report, through the same
	// render path as the served route.
	stats := read("stats/index.html")
	for _, want := range []string{"<h1>Stats</h1>", "2 entries", "0 authors", "Freshness"} {
		if !strings.Contains(stats, want) {
			t.Errorf("stats/index.html missing %q: %.400q", want, stats)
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

// TestExport_staticSearchPageFindsIndexedEntries guards the static export's
// client-side search against the search-index.json contract. The emitted page
// must read the same document fields the renderer writes, so a built site can
// find a known term and link its exported URL; the legacy d.t/d.d/… accessors
// returned nothing.
// writeAPIContent builds a content tree with an [api] site.toml fixture and
// its local openapi.json fixture, for API artifact tests.
func writeAPIContent(t *testing.T, siteToml string) string {
	t.Helper()

	content := writeContent(t)

	for dst, src := range map[string]string{
		"site.toml":    siteToml,
		"openapi.json": "openapi.json",
	} {
		body, err := os.ReadFile(filepath.Join("testdata", "api", src)) //nolint:gosec // G304: path is under the checked-in fixture directory
		if err != nil {
			t.Fatalf("read API fixture %s: %v", src, err)
		}

		if err := os.WriteFile(filepath.Join(content, dst), body, 0o600); err != nil { //nolint:gosec // G703: both paths are test-owned scratch/fixture directories
			t.Fatalf("write %s: %v", dst, err)
		}
	}

	return content
}

func TestExport_writesAPIPageAndSpecWhenConfigured(t *testing.T) {
	content := writeAPIContent(t, "site.toml")
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	page := readAsset(t, out, filepath.Join("api", "index.html"))
	for _, want := range []string{
		"<h1>API</h1>",
		`data-spec-url="/api/openapi.json"`,
		`href="/assets/css/api.css"`,
		`src="/assets/js/api.js"`,
		`href="/api"`,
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

	fixtureSpec, err := os.ReadFile(filepath.Join("testdata", "api", "openapi.json")) //nolint:gosec // G304: path is a checked-in fixture
	if err != nil {
		t.Fatalf("read API fixture: %v", err)
	}

	if spec := readAsset(t, out, filepath.Join("api", "openapi.json")); spec != string(fixtureSpec) {
		t.Errorf("api/openapi.json = %q, want the configured spec", spec)
	}

	if index := readAsset(t, out, "index.html"); !strings.Contains(index, `href="/api"`) {
		t.Errorf("configured API tab missing from exported index: %.400q", index)
	}

	if graph := readAsset(t, out, "graph.json"); !strings.Contains(graph, `"slug":"/api"`) {
		t.Errorf("graph.json missing the API page node: %.400q", graph)
	}
}

func TestExport_omitsAPIPageAndTabWhenUnconfigured(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	if _, err := os.Stat(filepath.Join(out, "api")); !os.IsNotExist(err) {
		t.Errorf("unconfigured export wrote an api artifact directory (stat err = %v)", err)
	}

	if index := readAsset(t, out, "index.html"); strings.Contains(index, `href="/api"`) {
		t.Errorf("unconfigured export rendered an API nav tab: %.400q", index)
	}
}

func TestExport_referencesRemoteAPISpecWithoutCopyingIt(t *testing.T) {
	content := writeAPIContent(t, "remote.toml")
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	page := readAsset(t, out, filepath.Join("api", "index.html"))
	if !strings.Contains(page, `data-spec-url="https://api.example.com/openapi.json"`) {
		t.Errorf("api/index.html did not point at the remote spec URL: %.400q", page)
	}

	if _, err := os.Stat(filepath.Join(out, "api", "openapi.json")); !os.IsNotExist(err) {
		t.Errorf("remote spec source emitted a local spec artifact (stat err = %v)", err)
	}
}

func TestExport_reportsAMissingConfiguredAPISpec(t *testing.T) {
	content := writeContent(t)

	siteToml, err := os.ReadFile(filepath.Join("testdata", "api", "site.toml")) //nolint:gosec // G304: path is a checked-in fixture
	if err != nil {
		t.Fatalf("read site.toml fixture: %v", err)
	}

	if err := os.WriteFile(filepath.Join(content, "site.toml"), siteToml, 0o600); err != nil { //nolint:gosec // G703: both paths are test-owned scratch/fixture directories
		t.Fatalf("write site.toml: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	err = export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme})
	if err == nil || !strings.Contains(err.Error(), "openapi.json") {
		t.Fatalf("Export with missing API spec = %v, want an error naming openapi.json", err)
	}
}

func TestExport_staticSearchPageFindsIndexedEntries(t *testing.T) {
	content := filepath.Join("testdata", "search-content")
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{
		Dir: content, Out: out, Title: "Search & Rescue", ThemeDir: fixtureTheme,
	}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	payload := readSearchIndex(t, out)

	doc := searchDocByTitle(payload.Docs, "Deep dive")
	if doc == nil {
		t.Fatalf("search-index.json has no Deep dive document: %v", payload.Docs)
	}

	// AC #2: the index contract is unchanged — every indexed field the page
	// needs is present under its established name.
	for _, field := range []string{"id", "url", "title", "summary", "aliases", "tags", "infobox", "body"} {
		if doc[field] == "" {
			t.Errorf("Deep dive search document lost %q: %v", field, doc)
		}
	}

	page := readAsset(t, out, "search/index.html")

	// AC #1: the page declares the contract's searchable fields.
	fields := staticSearchFields(t, page)

	wantFields := []string{"title", "aliases", "summary", "tags", "infobox", "body"}
	if !slices.Equal(fields, wantFields) {
		t.Errorf("static search FIELDS = %v, want the index contract %v", fields, wantFields)
	}

	if legacy := legacySearchFieldRE.FindString(page); legacy != "" {
		t.Errorf("static search page still reads the legacy field accessor %q", legacy)
	}

	// The filter itself must build its haystack from those fields with an empty
	// fallback (a document without aliases or tags must not match "undefined").
	for _, want := range []string{
		"FIELDS.map(f => doc[f] || '')",
		"const text = haystack(d);",
		"return terms.every(t => text.includes(t));",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("static search page no longer filters on the index fields: missing %q", want)
		}
	}

	// Results link the document's exported URL and display its title.
	if !strings.Contains(page, "a.href = doc.url") || !strings.Contains(page, "a.textContent = doc.title") {
		t.Error("static search results should link doc.url and display doc.title")
	}

	// Run the page's contract against the emitted payload: the known term only
	// exists in the fixture page's searchable fields.
	hits := searchDocsByFields(payload.Docs, fields, "quuxfinder")
	if len(hits) != 1 {
		t.Fatalf("contract search for quuxfinder = %d hits, want 1: %v", len(hits), hits)
	}

	if hits[0]["title"] != "Deep dive" {
		t.Errorf("hit title = %q, want Deep dive", hits[0]["title"])
	}

	if hits[0]["url"] != "/guides/deep-dive/" {
		t.Errorf("hit url = %q, want the exported directory-style URL", hits[0]["url"])
	}

	// The linked URL resolves in the export.
	hitPage := filepath.Join(filepath.FromSlash(strings.Trim(hits[0]["url"], "/")), "index.html")
	if readAsset(t, out, hitPage) == "" {
		t.Errorf("search hit url %q has no exported page", hits[0]["url"])
	}

	// Escaping: results build text nodes from the payload, never HTML, and the
	// page title is escaped.
	if !strings.Contains(page, "textContent") || strings.Contains(page, "innerHTML") {
		t.Error("static search page should render results as text nodes, not HTML")
	}

	if !strings.Contains(page, "<title>Search · Search &amp; Rescue</title>") {
		t.Errorf("static search page title is not escaped: %.200q", page)
	}

	if !strings.Contains(page, "No results for") {
		t.Error("static search page lost its empty state")
	}
}

// searchIndexPayload is the /search-index.json document shape.
type searchIndexPayload struct {
	Docs []map[string]string `json:"docs"`
}

// readSearchIndex decodes an exported site's search-index.json.
func readSearchIndex(t *testing.T, out string) searchIndexPayload {
	t.Helper()

	var payload searchIndexPayload

	if err := json.Unmarshal([]byte(readAsset(t, out, "search-index.json")), &payload); err != nil {
		t.Fatalf("search-index.json is not valid JSON: %v", err)
	}

	return payload
}

// searchDocByTitle returns the document with the given title, or nil.
func searchDocByTitle(docs []map[string]string, title string) map[string]string {
	for _, doc := range docs {
		if doc["title"] == title {
			return doc
		}
	}

	return nil
}

// staticSearchFields extracts the exported search page's FIELDS contract.
func staticSearchFields(t *testing.T, page string) []string {
	t.Helper()

	match := searchFieldsDeclRE.FindStringSubmatch(page)
	if match == nil {
		t.Fatalf("static search page has no FIELDS contract: %.400q", page)
	}

	var fields []string

	for _, quoted := range searchFieldNameRE.FindAllStringSubmatch(match[1], -1) {
		fields = append(fields, quoted[1])
	}

	return fields
}

// searchDocsByFields applies the page's field contract to index documents.
func searchDocsByFields(docs []map[string]string, fields []string, query string) []map[string]string {
	terms := strings.Fields(strings.ToLower(query))

	var hits []map[string]string

	for _, doc := range docs {
		parts := make([]string, 0, len(fields))
		for _, field := range fields {
			parts = append(parts, doc[field])
		}

		if matchesAllTerms(strings.ToLower(strings.Join(parts, " ")), terms) {
			hits = append(hits, doc)
		}
	}

	return hits
}

// matchesAllTerms reports whether text contains every term.
func matchesAllTerms(text string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(text, term) {
			return false
		}
	}

	return true
}

func TestExport_writesTheLinkGraph(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	artifact, err := os.ReadFile(filepath.Join(out, "graph.json")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("graph.json not exported: %v", err)
	}

	var payload struct {
		Nodes []struct {
			Slug  string `json:"slug"`
			Title string `json:"title"`
		} `json:"nodes"`
		Links []struct {
			Source string `json:"source"`
			Target string `json:"target"`
		} `json:"links"`
	}

	if err := json.Unmarshal(artifact, &payload); err != nil {
		t.Fatalf("graph.json is not valid JSON: %v", err)
	}

	// Two content pages plus the provider-owned stats route the theme
	// renders; the fixture corpus links Home and Getting Started both ways.
	slugs := make([]string, 0, len(payload.Nodes))
	for _, node := range payload.Nodes {
		slugs = append(slugs, node.Slug)

		if node.Slug == "/stats" && node.Title != "Stats" {
			t.Errorf("stats graph node title = %q, want Stats", node.Title)
		}
	}

	wantNodes := []string{"/guides/getting-started", "/index", "/stats"} // sorted by title
	if fmt.Sprint(slugs) != fmt.Sprint(wantNodes) {
		t.Errorf("graph.json nodes = %v, want %v: %s", slugs, wantNodes, artifact)
	}

	if len(payload.Links) != 2 {
		t.Errorf("graph.json links = %d, want 2: %s", len(payload.Links), artifact)
	}
}

func TestExport_skipsTheStatsPageWithoutAThemeTemplate(t *testing.T) {
	// A theme that ships no stats page builds without the page (the served
	// route answers 404 the same way) and names no stats graph node.
	content := writeContent(t)

	themeDir := t.TempDir()
	if err := copyTree(fixtureTheme, themeDir); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	if err := os.Remove(filepath.Join(themeDir, "templates", "stats.html")); err != nil {
		t.Fatalf("remove stats template: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")
	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: themeDir}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	if _, err := os.Stat(filepath.Join(out, "stats", "index.html")); !os.IsNotExist(err) {
		t.Errorf("stats/index.html written for a theme without the template: %v", err)
	}

	artifact, err := os.ReadFile(filepath.Join(out, "graph.json")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("graph.json not exported: %v", err)
	}

	if strings.Contains(string(artifact), `"slug":"/stats"`) {
		t.Errorf("graph.json lists /stats for a theme that cannot render it: %s", artifact)
	}
}

func TestExport_replacesTheOutputDirectory(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	if err := os.MkdirAll(out, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stale := filepath.Join(out, "stale.html")

	if err := os.WriteFile(stale, []byte("old"), 0o600); err != nil {
		t.Fatalf("write stale: %v", err)
	}

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale output survived the rebuild, want everything but assets/ replaced")
	}
}

// TestExport_firstBuildCreatesTheOutputTree names the first-build case: no
// previous tree to preserve, and the staging tree becomes the output with no
// leftover temporary directory beside it.
func TestExport_firstBuildCreatesTheOutputTree(t *testing.T) {
	content := writeContent(t)
	parent := t.TempDir()
	out := filepath.Join(parent, "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "First", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	for _, rel := range []string{"index.html", "search-index.json", "graph.json", filepath.Join("assets", "chroma.css")} {
		if _, err := os.Stat(filepath.Join(out, rel)); err != nil {
			t.Errorf("first build did not write %s: %v", rel, err)
		}
	}

	// The staging tree becomes the published root, so it must be traversable
	// by a static host, not just by the user who ran the build.
	info, err := os.Stat(out)
	if err != nil {
		t.Fatalf("stat output root: %v", err)
	}

	if perm := info.Mode().Perm(); perm != 0o755 {
		t.Errorf("output root mode = %o, want 0755", perm)
	}

	assertNoStagingDirs(t, parent, "dist")
}

// TestExport_preservesAssetsAndDropsStalePages covers the rebuild contract: a
// docs frontend builds straight into <out>/assets, so a later export must
// carry that tree over while dropping every page and payload the new content
// no longer produces.
func TestExport_preservesAssetsAndDropsStalePages(t *testing.T) {
	content := writeContent(t)
	parent := t.TempDir()
	out := filepath.Join(parent, "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "First", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("first Export: %v", err)
	}

	// The docs frontend writes straight into <out>/assets; a retired page and
	// a stale payload sit beside it from an earlier content tree.
	writeFileAt(t, out, filepath.Join("assets", "css", "app.css"), "/* frontend bundle */\n")
	writeFileAt(t, out, filepath.Join("assets", "js", "app.js"), "console.log('docs')\n")
	writeFileAt(t, out, filepath.Join("guides", "retired", "index.html"), "stale page\n")
	writeFileAt(t, out, "stale-index.json", "{}\n")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "Second", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("second Export: %v", err)
	}

	// Assets survive...
	for rel, want := range map[string]string{
		filepath.Join("assets", "css", "app.css"): "frontend bundle",
		filepath.Join("assets", "js", "app.js"):   "console.log",
	} {
		if got := readAsset(t, out, rel); !strings.Contains(got, want) {
			t.Errorf("preserved %s = %q, want %q", rel, got, want)
		}
	}

	// ...stale pages and payloads do not.
	for _, rel := range []string{
		filepath.Join("guides", "retired", "index.html"),
		filepath.Join("guides", "retired"),
		"stale-index.json",
	} {
		if _, err := os.Stat(filepath.Join(out, rel)); !os.IsNotExist(err) {
			t.Errorf("stale output %s survived the rebuild: %v", rel, err)
		}
	}

	// The rebuild is the new content, not a reused page.
	if html := readAsset(t, out, "index.html"); !strings.Contains(html, "Second") {
		t.Errorf("index.html did not come from the rebuild: %.200q", html)
	}

	assertNoStagingDirs(t, parent, "dist")
}

// TestExport_dropsPagesRemovedFromTheContentTree rebuilds after a page is
// deleted from the source: the old slug must not be served by the new build.
func TestExport_dropsPagesRemovedFromTheContentTree(t *testing.T) {
	content := writeContent(t)
	writeFileAt(t, content, filepath.Join("guides", "retired.md"), "---\ntitle: Retired\n---\n\nOld guide.\n")

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("first Export: %v", err)
	}

	retiredPage := filepath.Join(out, "guides", "retired", "index.html")
	if _, err := os.Stat(retiredPage); err != nil {
		t.Fatalf("first build did not export the page: %v", err)
	}

	if err := os.Remove(filepath.Join(content, "guides", "retired.md")); err != nil {
		t.Fatalf("remove content page: %v", err)
	}

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("second Export: %v", err)
	}

	if _, err := os.Stat(retiredPage); !os.IsNotExist(err) {
		t.Errorf("a page deleted from the content tree is still exported: %v", err)
	}

	if section := readAsset(t, out, filepath.Join("guides", "index.html")); strings.Contains(section, "Retired") {
		t.Error("section page still lists the deleted entry")
	}
}

// TestExport_assetLayersPreferTheProjectFrontend pins the documented
// precedence: the previous build's assets are the base layer, this run's theme
// assets refresh the files the theme owns, and the configured project frontend
// overrides both.
func TestExport_assetLayersPreferTheProjectFrontend(t *testing.T) {
	content := writeContent(t)

	themeDir := filepath.Join(t.TempDir(), "theme")
	if err := copyTree(fixtureTheme, themeDir); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	writeFileAt(t, themeDir, filepath.Join("assets", "shared.css"), "/* theme copy */\n")
	writeFileAt(t, themeDir, filepath.Join("assets", "theme-only.css"), "/* theme only */\n")

	frontend := filepath.Join(t.TempDir(), "bundle")
	writeFileAt(t, frontend, "shared.css", "/* project copy */\n")
	writeFileAt(t, frontend, filepath.Join("css", "app.css"), "/* project app */\n")

	out := filepath.Join(t.TempDir(), "dist")

	// A previous build left frontend output in <out>/assets, including an
	// outdated copy of a theme-owned file and a file this build knows nothing
	// about.
	writeFileAt(t, out, filepath.Join("assets", "shared.css"), "/* stale preserved */\n")
	writeFileAt(t, out, filepath.Join("assets", "chroma.css"), "/* stale chroma */\n")
	writeFileAt(t, out, filepath.Join("assets", "preserved-only.txt"), "kept\n")

	if err := export.Export(context.Background(), export.Options{
		Dir: content, Out: out, Title: "T", ThemeDir: themeDir, AssetsDir: frontend,
	}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	// The project frontend wins over the theme and the preserved base layer.
	if css := readAsset(t, out, filepath.Join("assets", "shared.css")); !strings.Contains(css, "project copy") {
		t.Errorf("assets/shared.css = %q, want the project frontend copy", css)
	}

	if css := readAsset(t, out, filepath.Join("assets", "css", "app.css")); !strings.Contains(css, "project app") {
		t.Errorf("assets/css/app.css = %q, want the project frontend copy", css)
	}

	// Theme assets win over a stale preserved copy of the same file.
	fixtureChroma, err := os.ReadFile(filepath.Join(fixtureTheme, "assets", "chroma.css")) //nolint:gosec // G304: checked-in fixture path
	if err != nil {
		t.Fatalf("read fixture chroma.css: %v", err)
	}

	if got := readAsset(t, out, filepath.Join("assets", "chroma.css")); got != string(fixtureChroma) {
		t.Error("assets/chroma.css was not refreshed from the theme over the preserved copy")
	}

	// Files only the preserved base layer has survive the swap.
	if got := readAsset(t, out, filepath.Join("assets", "preserved-only.txt")); !strings.Contains(got, "kept") {
		t.Errorf("assets/preserved-only.txt = %q, want the preserved file", got)
	}

	if _, err := os.Stat(filepath.Join(out, "assets", "theme-only.css")); err != nil {
		t.Errorf("theme-only asset missing: %v", err)
	}
}

// TestExport_failedBuildKeepsThePreviousOutput covers both failure points: a
// build that never reaches staging (bad theme) and one that fails after pages
// are rendered (missing asset source). Neither may touch the previous
// artifact, and neither may leave a staging tree behind.
func TestExport_failedBuildKeepsThePreviousOutput(t *testing.T) {
	content := writeContent(t)
	parent := t.TempDir()
	out := filepath.Join(parent, "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "Kept", ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("first Export: %v", err)
	}

	writeFileAt(t, out, filepath.Join("assets", "css", "app.css"), "/* frontend bundle */\n")

	index := readAsset(t, out, "index.html")

	missingTheme := filepath.Join(t.TempDir(), "no-such-theme")
	missingFrontend := filepath.Join(t.TempDir(), "no-such-frontend")

	cases := []struct {
		name    string
		wantErr string
		opts    export.Options
	}{
		{
			name:    "before staging",
			wantErr: missingTheme,
			opts:    export.Options{Dir: content, Out: out, Title: "Broken", ThemeDir: missingTheme},
		},
		{
			name:    "after pages rendered",
			wantErr: missingFrontend,
			opts: export.Options{
				Dir: content, Out: out, Title: "Broken", ThemeDir: fixtureTheme,
				AssetsDir: missingFrontend,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := export.Export(context.Background(), tc.opts)
			if err == nil {
				t.Fatal("Export succeeded, want a failure")
			}

			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("failure = %v, want it to name %q", err, tc.wantErr)
			}

			// A missing input is named by path, not reported as the bare
			// filesystem root the walker opened.
			if strings.Contains(err.Error(), "stat .:") {
				t.Errorf("failure = %v, want the input path, not `stat .`", err)
			}

			if got := readAsset(t, out, "index.html"); got != index {
				t.Error("failed build changed the previous index.html")
			}

			if got := readAsset(t, out, filepath.Join("assets", "css", "app.css")); !strings.Contains(got, "frontend bundle") {
				t.Error("failed build lost the previous assets")
			}

			assertNoStagingDirs(t, parent, "dist")
		})
	}
}

func TestExport_refusesDangerousOutputDirs(t *testing.T) {
	content := writeContent(t)

	for _, out := range []string{".", "..", "/"} {
		if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme}); err == nil ||
			!strings.Contains(err.Error(), "refusing") {
			t.Errorf("Export(out=%q) = %v, want refusal", out, err)
		}
	}
}

// TestExport_refusesAFrontendInsideTheOutputTree keeps a project frontend that
// lives under --out (but not at out/assets) from being deleted by the swap.
func TestExport_refusesAFrontendInsideTheOutputTree(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	frontend := filepath.Join(out, "frontend")
	writeStylesheet(t, frontend, "inside the output")

	err := export.Export(context.Background(), export.Options{
		Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme, AssetsDir: frontend,
	})
	if err == nil || !strings.Contains(err.Error(), "inside the output directory") {
		t.Fatalf("Export with a frontend inside --out = %v, want a refusal", err)
	}

	if _, err := os.Stat(filepath.Join(frontend, "css", "app.css")); err != nil {
		t.Errorf("refused build removed the frontend source: %v", err)
	}

	assertNoStagingDirs(t, filepath.Dir(out), "dist")
}

// TestExport_allowsFrontendsOutsideOrAtTheOutputAssets pins the allowed side
// of the location guard: an ordinary sibling frontend and the docs layout that
// builds straight into <out>/assets both export, so the primary target layout
// cannot be rejected by a regression.
func TestExport_allowsFrontendsOutsideOrAtTheOutputAssets(t *testing.T) {
	content := writeContent(t)

	t.Run("sibling frontend", func(t *testing.T) {
		root := t.TempDir()
		out := filepath.Join(root, "dist")
		frontend := filepath.Join(root, "bundle")

		writeStylesheet(t, frontend, "sibling bundle")

		if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme, AssetsDir: frontend}); err != nil {
			t.Fatalf("Export: %v", err)
		}

		if css := readAsset(t, out, filepath.Join("assets", "css", "app.css")); !strings.Contains(css, "sibling bundle") {
			t.Errorf("exported app.css = %q, want the sibling bundle", css)
		}
	})

	t.Run("frontend at out/assets", func(t *testing.T) {
		root := t.TempDir()
		out := filepath.Join(root, "dist")
		frontend := filepath.Join(out, "assets")

		writeStylesheet(t, frontend, "docs frontend build")

		if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, Title: "T", ThemeDir: fixtureTheme, AssetsDir: frontend}); err != nil {
			t.Fatalf("Export: %v", err)
		}

		if css := readAsset(t, out, filepath.Join("assets", "css", "app.css")); !strings.Contains(css, "docs frontend build") {
			t.Errorf("exported app.css = %q, want the preserved docs frontend build", css)
		}
	})
}

func TestExport_rejectsMissingContentDirectory(t *testing.T) {
	err := export.Export(context.Background(), export.Options{Dir: filepath.Join(os.TempDir(), "no-such-wiki-content"), Out: filepath.Join(t.TempDir(), "dist"), ThemeDir: fixtureTheme})
	if err == nil || !strings.Contains(err.Error(), "content directory") {
		t.Fatalf("Export with missing dir = %v, want content-directory error", err)
	}
}

func TestExport_readsTheContentSiteToml(t *testing.T) {
	content := writeContent(t)

	if err := os.WriteFile(filepath.Join(content, "site.toml"), []byte(`
title = "Configured Title"
description = "From site.toml"

[[sections]]
name = "guides"
prefix = "/guides/"
title = "Handbooks"
`), 0o600); err != nil {
		t.Fatalf("write site.toml: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	index, err := os.ReadFile(filepath.Join(out, "index.html")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("index: %v", err)
	}

	if !strings.Contains(string(index), "<title>Configured Title</title>") {
		t.Errorf("title not taken from site.toml: %.200q", index)
	}

	if !strings.Contains(string(index), "Handbooks") {
		t.Errorf("section title from site.toml missing: %.300q", index)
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
`), 0o600); err != nil {
		t.Fatalf("theme.toml: %v", err)
	}

	// Override the index template to prove template overlay works too.
	if err := os.WriteFile(filepath.Join(themeDir, "templates", "index.html"), []byte(
		`{{define "index"}}{{template "partials/header" .}}<p id="brand">BRAND INDEX</p>{{template "partials/footer" .}}{{end}}`,
	), 0o600); err != nil {
		t.Fatalf("index template: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: themeDir}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	index, err := os.ReadFile(filepath.Join(out, "index.html")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("index: %v", err)
	}

	if !strings.Contains(string(index), `id="brand"`) {
		t.Errorf("brand template override not applied: %.200q", index)
	}

	if !strings.Contains(string(index), "--hex-color-accent:#ff0066;") {
		t.Errorf("brand tokens not applied: %.300q", index)
	}
}

// TestExport_exampleSiteBuilds builds examples/wiki — the canonical demo —
// so the example cannot silently drift from the engine.
func TestExport_exampleSiteBuilds(t *testing.T) {
	root := filepath.Join("..", "..")
	content := filepath.Join(root, "examples", "wiki", "content")

	if _, err := os.Stat(content); err != nil {
		t.Skipf("example site not found: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	// The theme comes from content/site.toml's `theme` key (no flag), so the
	// example's declared layout is proven by this build as well.
	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out}); err != nil {
		t.Fatalf("Export(example): %v", err)
	}

	read := func(rel string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(out, rel)) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}

		return string(data)
	}

	index := read("index.html")

	assertExampleIndexIdentity(t, index)
	assertExampleEntryFeatures(t, read("guides/getting-started/index.html"))
	assertExampleSectionLayouts(t, read)
	assertExampleTemplateScripts(t, read("guides/template-scripts/index.html"))

	assertExampleBreadcrumbs(t, read)
	assertExampleStats(t, read)
	assertExampleAPI(t, read)
}

// assertExampleAPI checks the demo site mirrors the API docs tab pattern: a
// configured [api] spec renders the page with the site-owned asset bundle and
// emits the spec artifact beside it.
func assertExampleAPI(t *testing.T, read func(string) string) {
	t.Helper()

	page := read(filepath.Join("api", "index.html"))
	for _, want := range []string{
		`data-spec-url="/api/openapi.json"`,
		`href="/assets/css/api.css"`,
		`src="/assets/js/api.js"`,
		">API</h1>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("example API page missing %q", want)
		}
	}

	if !strings.Contains(read("index.html"), `href="/api"`) {
		t.Error("example index missing the API nav tab")
	}

	if spec := read(filepath.Join("api", "openapi.json")); !strings.Contains(spec, "hex wiki demo API") {
		t.Errorf("example api/openapi.json = %.200q, want the committed demo spec", spec)
	}
}

// assertExampleIndexIdentity checks the example's site identity and branding
// survived the build.
func assertExampleIndexIdentity(t *testing.T, index string) {
	t.Helper()

	for _, want := range []string{
		"<title>hex wiki demo</title>", // site identity from site.toml
		"◆ hex wiki demo",              // brand header override
		"--hex-color-accent:#5b21b6;",  // brand token
		"Guides",                       // configured section title
	} {
		if !strings.Contains(index, want) {
			t.Errorf("example index missing %q", want)
		}
	}
}

// assertExampleEntryFeatures checks the content pipeline features survive.
func assertExampleEntryFeatures(t *testing.T, entry string) {
	t.Helper()

	for _, want := range []string{`class="infobox `, `class="callout callout--tip"`, `href="/guides/theming"`} {
		if !strings.Contains(entry, want) {
			t.Errorf("example entry missing %q", want)
		}
	}
}

// assertExampleTemplateScripts checks the example's colocated .lua/.tl/.fnl
// template scripts rendered through both a .gotmpl and a .pug partial on the
// Template scripts guide page.
func assertExampleTemplateScripts(t *testing.T, entry string) {
	t.Helper()

	for _, want := range []string{
		`data-script-demo="gotmpl"`,
		`data-script-demo="pug"`,
		`<span class="inline-flex rounded-full border border-line bg-surface px-2.5 py-0.5 text-xs">template scripts demo</span>`,
		`<span class="inline-flex rounded-full border border-line bg-surface px-2.5 py-0.5 text-xs">Template scripts</span>`,
		"fennel:demo edition",
		`<p class="m-0">pug:world</p>`,
	} {
		if !strings.Contains(entry, want) {
			t.Errorf("example template-scripts entry missing %q", want)
		}
	}
}

// assertExampleSectionLayouts checks the per-section layouts: the theme
// branches on .Entry.Section.Name, so guides get the framed guide header and
// a numbered outline while other sections keep the reference header and the
// bullet outline.
func assertExampleSectionLayouts(t *testing.T, read func(string) string) {
	t.Helper()

	entry := read("guides/getting-started/index.html")
	if !strings.Contains(entry, `data-entry-layout="guide"`) {
		t.Error("guides entry missing the guide layout marker")
	}

	guideHeader := element(t, entry, `<header class="entry-header entry-header--guide`, `</header>`)
	for _, want := range []string{`>Guide</span>`, `Getting Started</h1>`, "Frontmatter, wikilinks"} {
		if !strings.Contains(guideHeader, want) {
			t.Errorf("guide header missing %q", want)
		}
	}

	guideTOC := element(t, entry, `<nav class="toc`, `</nav>`)
	for _, want := range []string{`data-toc`, "In this guide", "<ol", "list-decimal"} {
		if !strings.Contains(guideTOC, want) {
			t.Errorf("guide outline missing %q", want)
		}
	}

	concept := read("concepts/service-provider/index.html")
	if !strings.Contains(concept, `data-entry-layout="reference"`) {
		t.Error("concepts entry missing the reference layout marker")
	}

	conceptTOC := element(t, concept, `<nav class="toc`, `</nav>`)
	for _, want := range []string{`data-toc`, "On this page", "<ul", "list-disc"} {
		if !strings.Contains(conceptTOC, want) {
			t.Errorf("reference outline missing %q", want)
		}
	}

	if strings.Contains(concept, "entry-header--guide") {
		t.Error("concepts entry rendered the guides header")
	}

	for page, unwanted := range map[string]string{entry: "On this page", concept: "In this guide"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("entry renders another section's layout: found %q", unwanted)
		}
	}
}

// assertExampleBreadcrumbs checks the Home › Section › Page trails on entry,
// section, tag and root-fallback pages.
func assertExampleBreadcrumbs(t *testing.T, read func(string) string) {
	t.Helper()

	trail := breadcrumb(t, read("guides/getting-started/index.html"))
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
}

// assertExampleStats checks the reader-facing maintenance signals on the index
// and the provider-owned /stats detail page.
func assertExampleStats(t *testing.T, read func(string) string) {
	t.Helper()

	if !strings.Contains(read("concepts/service-provider/index.html"), "verify--expired") {
		t.Error("expired verification pill missing on the service-provider entry")
	}

	// The index surfaces the reader-facing maintenance signals (freshness at a
	// glance) and links to the provider-owned detail page; empty signal rows
	// stay hidden. The demo corpus has owners and verification but no red links.
	index := read("index.html")
	for _, want := range []string{
		`data-stats-freshness`,
		"2 verified · 1 expired · 2 unverified",
		"40% verified",
		`href="/stats"`,
	} {
		if !strings.Contains(index, want) {
			t.Errorf("example index missing stats signal %q", want)
		}
	}

	if strings.Contains(index, "data-stats-wanted") {
		t.Error("example index rendered a wanted-pages row for a corpus without red links")
	}

	// /stats renders the full detail: freshness, expired pages with staleness,
	// owners, and counts; the empty wanted/empty-state sections stay out.
	stats := read("stats/index.html")
	for _, want := range []string{
		"Stats",
		"red links",
		`data-stats-freshness`,
		"40% verified",
		`data-stats-expired`,
		"Stale pages",
		"days stale",
		`data-stats-owners`,
		"Page owners",
		"@jorb",
	} {
		if !strings.Contains(stats, want) {
			t.Errorf("example stats page missing %q", want)
		}
	}

	for _, unwanted := range []string{`data-stats-wanted`, `data-stats-empty`} {
		if strings.Contains(stats, unwanted) {
			t.Errorf("example stats page rendered %q without data", unwanted)
		}
	}
}

// TestExport_docsSiteShipsFaviconSet builds docs/wiki — the release docs
// site — and checks the head links resolve to the icon and manifest files the
// build copies, so a renamed or missing asset cannot ship as a 404.
func TestExport_docsSiteShipsFaviconSet(t *testing.T) {
	root := filepath.Join("..", "..")
	content := filepath.Join(root, "docs", "wiki", "content")

	if _, err := os.Stat(content); err != nil {
		t.Skipf("docs site not found: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	// Theme and assets come from content/site.toml (no flags): the dogfood
	// site declares its own layout, so this is the zero-flag build.
	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out}); err != nil {
		t.Fatalf("Export(docs): %v", err)
	}

	index, err := os.ReadFile(filepath.Join(out, "index.html")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("index.html: %v", err)
	}

	assertFaviconLinks(t, string(index))
	assertFaviconPNGSizes(t, out)

	assertFaviconICOContainer(t, out)
	assertManifest(t, out)
	assertDocsAPITabDeferred(t, out, string(index))
}

// assertDocsAPITabDeferred records the TASK-100 dogfood decision: docs/wiki
// ships the pattern but publishes no app HTTP API, so its [api] spec stays
// unset and no API tab, page, or spec artifact is built.
func assertDocsAPITabDeferred(t *testing.T, out, index string) {
	t.Helper()

	if strings.Contains(index, `href="/api"`) {
		t.Error("docs/wiki rendered an API nav tab without an [api] spec")
	}

	if _, err := os.Stat(filepath.Join(out, "api")); !os.IsNotExist(err) {
		t.Errorf("docs/wiki exported an api artifact without an [api] spec (stat err = %v)", err)
	}
}

// assertFaviconLinks checks every icon link goes through the asset helper, so
// the hrefs are the /assets/ URLs the build copies the files to.
func assertFaviconLinks(t *testing.T, index string) {
	t.Helper()

	for _, want := range []string{
		`<link rel="icon" href="/assets/favicon.ico"`,
		`<link rel="icon" type="image/svg+xml" href="/assets/favicon.svg">`,
		`<link rel="icon" type="image/png" sizes="32x32" href="/assets/favicon-32x32.png">`,
		`<link rel="apple-touch-icon" sizes="180x180" href="/assets/apple-touch-icon.png">`,
		`<link rel="manifest" href="/assets/manifest.webmanifest">`,
	} {
		if !strings.Contains(index, want) {
			t.Errorf("docs index missing %q", want)
		}
	}
}

// assertFaviconPNGSizes checks PNG dimensions match the sizes the head
// advertises.
func assertFaviconPNGSizes(t *testing.T, out string) {
	t.Helper()

	for name, size := range map[string]int{
		"favicon-32x32.png":    32,
		"favicon-192x192.png":  192,
		"favicon-512x512.png":  512,
		"apple-touch-icon.png": 180,
	} {
		width, height := pngSize(t, filepath.Join(out, "assets", name))
		if width != size || height != size {
			t.Errorf("%s is %dx%d, want %dx%d", name, width, height, size, size)
		}
	}
}

// assertFaviconICOContainer checks the .ico is a three-image container of 16,
// 32 and 48 px PNG payloads.
func assertFaviconICOContainer(t *testing.T, out string) {
	t.Helper()

	// The .ico is a three-image container of 16, 32 and 48 px PNG payloads.
	ico, err := os.ReadFile(filepath.Join(out, "assets", "favicon.ico")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("favicon.ico: %v", err)
	}

	if len(ico) < 6 || binary.LittleEndian.Uint16(ico) != 0 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		t.Fatalf("favicon.ico is not an icon container: %.8x", ico)
	}

	if count := int(binary.LittleEndian.Uint16(ico[4:])); count != 3 {
		t.Fatalf("favicon.ico holds %d images, want 3", count)
	}

	for i, want := range []byte{16, 32, 48} {
		entry := ico[6+16*i:]
		if len(entry) < 16 {
			t.Fatalf("favicon.ico entry %d is truncated", i)
		}

		if entry[0] != want || entry[1] != want {
			t.Errorf("favicon.ico image %d is %dx%d, want %dx%d", i, entry[0], entry[1], want, want)
		}

		length := binary.LittleEndian.Uint32(entry[8:])
		offset := binary.LittleEndian.Uint32(entry[12:])

		if int(offset)+int(length) > len(ico) {
			t.Fatalf("favicon.ico entry %d points past the file", i)
		}

		if payload := ico[offset:]; !bytes.HasPrefix(payload, []byte("\x89PNG\r\n\x1a\n")) {
			t.Errorf("favicon.ico image %d is not a PNG payload", i)
		}
	}
}

// assertManifest checks the web manifest is valid JSON, carries the install
// metadata, and points at icons that exist beside it.
func assertManifest(t *testing.T, out string) {
	t.Helper()

	// The manifest must be valid JSON, carry the install metadata, and point
	// at icons that exist beside it.
	raw, err := os.ReadFile(filepath.Join(out, "assets", "manifest.webmanifest")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("manifest.webmanifest: %v", err)
	}

	var manifest struct {
		Name            string `json:"name"`
		ShortName       string `json:"short_name"`
		StartURL        string `json:"start_url"`
		Display         string `json:"display"`
		ThemeColor      string `json:"theme_color"`
		BackgroundColor string `json:"background_color"`
		Icons           []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
			Type  string `json:"type"`
		} `json:"icons"`
	}

	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("manifest.webmanifest is not valid JSON: %v", err)
	}

	for field, value := range map[string]string{
		"name":             manifest.Name,
		"short_name":       manifest.ShortName,
		"start_url":        manifest.StartURL,
		"display":          manifest.Display,
		"theme_color":      manifest.ThemeColor,
		"background_color": manifest.BackgroundColor,
	} {
		if value == "" {
			t.Errorf("manifest.webmanifest missing %q", field)
		}
	}

	if len(manifest.Icons) != 3 {
		t.Fatalf("manifest lists %d icons, want 3 (192, 512, svg)", len(manifest.Icons))
	}

	for _, icon := range manifest.Icons {
		// srcs resolve against the manifest's own /assets/ URL.
		path := filepath.Join(out, "assets", filepath.FromSlash(icon.Src))

		if _, err := os.Stat(path); err != nil {
			t.Errorf("manifest icon %q missing from the build: %v", icon.Src, err)

			continue
		}

		switch icon.Type {
		case "image/png":
			width, height := pngSize(t, path)

			if got := fmt.Sprintf("%dx%d", width, height); got != icon.Sizes {
				t.Errorf("manifest icon %q declares %s but the file is %s", icon.Src, icon.Sizes, got)
			}
		case "image/svg+xml":
			body, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}

			if !bytes.Contains(body, []byte("<svg")) {
				t.Errorf("manifest icon %q is not an SVG", icon.Src)
			}
		default:
			t.Errorf("manifest icon %q has unexpected type %q", icon.Src, icon.Type)
		}
	}
}

// TestExport_docsSiteSelectsTheReferenceEntryLayout builds docs/wiki — the
// dogfood site — and checks its /reference/lua/repl-hooks entry, which lives
// under the reference section prefix but still renders the reference branch of
// the shared per-section entry template, so the docs theme cannot drift from
// the example that exercises the guides branch.
func TestExport_docsSiteSelectsTheReferenceEntryLayout(t *testing.T) {
	root := filepath.Join("..", "..")
	content := filepath.Join(root, "docs", "wiki", "content")

	if _, err := os.Stat(content); err != nil {
		t.Skipf("docs site not found: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out}); err != nil {
		t.Fatalf("Export(docs): %v", err)
	}

	entry, err := os.ReadFile(filepath.Join(out, "reference", "lua", "repl-hooks", "index.html")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("reference/lua/repl-hooks/index.html: %v", err)
	}

	page := string(entry)

	for _, want := range []string{`data-entry-layout="reference"`, `data-toc`, "On this page"} {
		if !strings.Contains(page, want) {
			t.Errorf("docs entry missing %q", want)
		}
	}

	if strings.Contains(page, "entry-header--guide") {
		t.Error("docs reference entry rendered the guides layout")
	}
}

// pngSize reads a PNG's dimensions from its header.
func pngSize(t *testing.T, path string) (int, int) {
	t.Helper()

	f, err := os.Open(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()

	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}

	return cfg.Width, cfg.Height
}

// element returns the first block in page that opens with open and closes
// with closeTag, so assertions target that element rather than the same
// words elsewhere on the page.
func element(t *testing.T, page, open, closeTag string) string {
	t.Helper()

	start := strings.Index(page, open)
	if start < 0 {
		t.Fatalf("page has no %q block", open)
	}

	end := strings.Index(page[start:], closeTag)
	if end < 0 {
		t.Fatalf("%q block is not closed", open)
	}

	return page[start : start+end+len(closeTag)]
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
			return os.MkdirAll(target, 0o750)
		}

		data, err := os.ReadFile(p) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			return err
		}

		return os.WriteFile(target, data, 0o600) //nolint:gosec // G703: both paths are test-owned scratch/fixture directories
	})
}

// TestExport_docsSiteShipsThemeableHighlightCSS guards the chroma stylesheet
// contract: the base text colour must follow the theme token (identifiers and
// punctuation stay legible), and the dark palette must apply both for the
// explicit theme toggle and for OS dark without an explicit light choice.
func TestExport_docsSiteShipsThemeableHighlightCSS(t *testing.T) {
	root := filepath.Join("..", "..")
	content := filepath.Join(root, "docs", "wiki", "content")

	if _, err := os.Stat(content); err != nil {
		t.Skipf("docs site not found: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out}); err != nil {
		t.Fatalf("Export(docs): %v", err)
	}

	css, err := os.ReadFile(filepath.Join(out, "assets", "chroma.css")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("chroma.css: %v", err)
	}

	for _, want := range []string{
		`.chroma { color: var(--hex-color-text)`,
		`:root[data-theme="dark"] .chroma {`,
		`@media (prefers-color-scheme: dark)`,
		`:root:not([data-theme="light"]) .chroma .k`,
		// Classes github-dark omits must be reset, not left light-palette dark.
		`:root[data-theme="dark"] .chroma .p { color: var(--hex-color-text) }`,
		`:root[data-theme="dark"] .chroma .nx { color: var(--hex-color-text) }`,
		`:root:not([data-theme="light"]) .chroma .p { color: var(--hex-color-text) }`,
	} {
		if !strings.Contains(string(css), want) {
			t.Errorf("chroma.css missing %q", want)
		}
	}

	// The theme owns the block background; chroma must not paint over it.
	if strings.Contains(string(css), "background-color: #0d1117") {
		t.Error("chroma.css still sets a fixed code-block background")
	}
}

// writeSiblingProject lays out a content tree with its theme and its built
// frontend as siblings — the conventional fallback layout — and returns the
// content directory. Nothing is configured: the layout is resolved from the
// tree.
func writeSiblingProject(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	content := filepath.Join(root, "content")

	files := map[string]string{
		"index.md":                  "---\ntitle: Home\n---\n\nWelcome to the sibling project.\n",
		"guides/getting-started.md": "---\ntitle: Getting Started\n---\n\n# Getting Started\n\nBody.\n",
	}

	for name, body := range files {
		path := filepath.Join(content, name)

		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
		}

		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	if err := copyTree(fixtureTheme, filepath.Join(root, "theme")); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	writeStylesheet(t, filepath.Join(root, "public"), "sibling stylesheet")

	return content
}

// writeStylesheet puts a marker stylesheet into a project's built frontend
// directory, at the path a conventional public/ frontend builds to.
func writeStylesheet(t *testing.T, dir, marker string) {
	t.Helper()

	writeFileAt(t, dir, filepath.Join("css", "app.css"), "/* "+marker+" */\nbody{color:#111}\n")
}

// writeFileAt writes body to dir/rel, creating parent directories, for scratch
// files a test needs on disk.
func writeFileAt(t *testing.T, dir, rel, body string) {
	t.Helper()

	full := filepath.Join(dir, rel)

	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(full), err)
	}

	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// assertNoStagingDirs fails when a build left a staging or backup directory
// beside out.
func assertNoStagingDirs(t *testing.T, parent, base string) {
	t.Helper()

	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatalf("read %s: %v", parent, err)
	}

	prefix := "." + base + ".tmp-"

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			t.Errorf("build left temporary output %q beside %q", e.Name(), base)
		}
	}
}

// readAsset reads one exported file, failing when the build did not write it.
func readAsset(t *testing.T, out, rel string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(out, rel)) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("missing %s: %v", rel, err)
	}

	return string(data)
}

// TestExport_zeroFlagsResolvesTheSiblingLayout proves the zero-flag build: a
// content tree whose theme and frontend build sit beside it needs no
// --theme/--assets flags, and the exported site carries the theme plus the
// project's stylesheet.
func TestExport_zeroFlagsResolvesTheSiblingLayout(t *testing.T) {
	content := writeSiblingProject(t)
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	if html := readAsset(t, out, filepath.Join("guides", "getting-started", "index.html")); !strings.Contains(html, "Getting Started") {
		t.Errorf("entry page did not render the content tree: %.200q", html)
	}

	// Theme-owned asset, copied from the sibling theme/ dir.
	if _, err := os.Stat(filepath.Join(out, "assets", "chroma.css")); err != nil {
		t.Errorf("theme asset not exported from the sibling theme: %v", err)
	}

	if css := readAsset(t, out, filepath.Join("assets", "css", "app.css")); !strings.Contains(css, "sibling stylesheet") {
		t.Errorf("exported app.css = %q, want the sibling public/ stylesheet", css)
	}
}

// TestExport_readsTheLayoutFromSiteToml proves site.toml's theme/assets keys
// drive resolution: the dirs are deliberately non-standard and live outside
// the content tree, so only the config can find them.
func TestExport_readsTheLayoutFromSiteToml(t *testing.T) {
	root := t.TempDir()
	content := filepath.Join(root, "site", "content")

	if err := os.MkdirAll(content, 0o750); err != nil {
		t.Fatalf("mkdir content: %v", err)
	}

	if err := os.WriteFile(filepath.Join(content, "index.md"), []byte("---\ntitle: Home\n---\n\nBody.\n"), 0o600); err != nil {
		t.Fatalf("write index: %v", err)
	}

	if err := copyTree(fixtureTheme, filepath.Join(root, "brand-theme")); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	writeStylesheet(t, filepath.Join(root, "bundle"), "configured stylesheet")

	siteToml, err := os.ReadFile(filepath.Join("testdata", "layout", "site.toml"))
	if err != nil {
		t.Fatalf("read layout fixture: %v", err)
	}

	if err := os.WriteFile(filepath.Join(content, "site.toml"), siteToml, 0o600); err != nil { //nolint:gosec // G703: both paths are test-owned scratch/fixture directories
		t.Fatalf("write site.toml: %v", err)
	}

	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	if _, err := os.Stat(filepath.Join(out, "assets", "chroma.css")); err != nil {
		t.Errorf("theme asset not exported from the site.toml-declared theme: %v", err)
	}

	if css := readAsset(t, out, filepath.Join("assets", "css", "app.css")); !strings.Contains(css, "configured stylesheet") {
		t.Errorf("exported app.css = %q, want the site.toml-declared bundle stylesheet", css)
	}
}

// TestExport_reportsTheMissingThemeWhenNothingResolves keeps the clear error a
// project without any theme gets: it names the conventional path and how to
// supply one.
func TestExport_reportsTheMissingThemeWhenNothingResolves(t *testing.T) {
	content := writeContent(t)

	err := export.Export(context.Background(), export.Options{Dir: content, Out: filepath.Join(t.TempDir(), "dist")})
	if err == nil || !strings.Contains(err.Error(), "theme") {
		t.Fatalf("Export with no theme = %v, want a missing-theme error", err)
	}

	for _, want := range []string{"site.toml", "pass --theme"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing-theme error %q does not mention %q", err, want)
		}
	}
}
