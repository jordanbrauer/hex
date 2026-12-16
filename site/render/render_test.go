package render_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/theme"
)

//go:embed testdata
var testdataFS embed.FS

func contentFS(t *testing.T) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/content")
	if err != nil {
		t.Fatalf("sub testdata: %v", err)
	}

	return s
}

func newSite(t *testing.T) *site.Site {
	t.Helper()

	return newSiteWithAPI(t, site.API{})
}

func newSiteWithAPI(t *testing.T, api site.API) *site.Site {
	t.Helper()

	s, err := site.Build(context.Background(), site.Options{
		Source:   contentFS(t),
		Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
		Info:     site.SiteInfo{Title: "Docs", Description: "Everything"},
		API:      api,
		Now:      func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

func newRenderer(t *testing.T, opts render.Options) *render.Renderer {
	t.Helper()

	site := newSite(t)

	fixture, err := theme.FromDirectory(os.DirFS("testdata/theme"))
	if err != nil {
		t.Fatalf("fixture theme: %v", err)
	}

	opts.Theme = fixture
	opts.Now = func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) }

	r, err := render.New(site, opts)
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	return r
}

// buildSite builds a site from source with the fixture clock, for corpora
// that differ from the shared fixture tree (e.g. the empty state).
func buildSite(t *testing.T, source fs.FS) *site.Site {
	t.Helper()

	s, err := site.Build(context.Background(), site.Options{
		Source: source,
		Info:   site.SiteInfo{Title: "Docs", Description: "Everything"},
		Now:    func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

func renderString(t *testing.T, fn func(io.Writer) error) string {
	t.Helper()

	var buf bytes.Buffer
	if err := fn(&buf); err != nil {
		t.Fatalf("render: %v", err)
	}

	return buf.String()
}

func TestRenderer_indexListsSectionsAndStats(t *testing.T) {
	r := newRenderer(t, render.Options{})

	html := renderString(t, r.Index)

	for _, want := range []string{
		"<title>Docs</title>",
		"Getting Started",
		"Guides",
		"entries</span>",
		"Built with hex/site",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("index page missing %q", want)
		}
	}
}

func TestRenderer_indexSurfacesFreshnessAndWantedTargets(t *testing.T) {
	r := newRenderer(t, render.Options{})

	html := renderString(t, r.Index)

	for _, want := range []string{
		`class="stats-freshness"`, // the fixture corpus has verified and expired pages
		"1 verified \u00b7 1 expired \u00b7 2 unverified",
		"25% fresh", // 1 verified of 4 entries
		`class="stats-wanted"`,
		"Nowhere Land",
		`href="/stats"`, // the detail page is always one click away
	} {
		if !strings.Contains(html, want) {
			t.Errorf("index page missing %q: %.600q", want, html)
		}
	}
}

func TestRenderer_indexHidesEmptyStatsSignals(t *testing.T) {
	for name, source := range map[string]fs.FS{
		"empty corpus": fstest.MapFS{},
		"corpus without signals": fstest.MapFS{
			"page.md": {Data: []byte("---\ntitle: Plain Page\n---\n\nNo verification, owner, or red links here.\n")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := render.New(buildSite(t, source), render.Options{Theme: mustTheme(t)})
			if err != nil {
				t.Fatalf("render.New: %v", err)
			}

			html := renderString(t, r.Index)

			for _, unwanted := range []string{`class="stats-freshness"`, `class="stats-wanted"`, "Wanted pages", "% fresh"} {
				if strings.Contains(html, unwanted) {
					t.Errorf("index page rendered %q without data: %.600q", unwanted, html)
				}
			}

			if !strings.Contains(html, `href="/stats"`) {
				t.Errorf("index page missing the stats link: %.600q", html)
			}
		})
	}
}

func TestRenderer_statsPagePluralizesSingleCounts(t *testing.T) {
	// One page, one owner, one expired day, and one red-link target: every
	// count line must use its singular form.
	source := fstest.MapFS{
		"only.md": {Data: []byte("---\ntitle: Only Page\nowner: \"@solo\"\nverified_until: 2026-05-31\n---\n\nSee [[Missing Target]].\n")},
	}

	r, err := render.New(buildSite(t, source), render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.Stats)

	for _, want := range []string{"1 entry", "1 red link", "1 author", "1 day stale", "1 red-link target"} {
		if !strings.Contains(html, want) {
			t.Errorf("singular stats page missing %q: %.600q", want, html)
		}
	}

	for _, unwanted := range []string{"1 entries", "1 red links", "1 authors", "1 days stale", "1 red-link targets"} {
		if strings.Contains(html, unwanted) {
			t.Errorf("singular stats page rendered %q: %.600q", unwanted, html)
		}
	}
}

func TestRenderer_entryRendersBodyTOCAndBacklinks(t *testing.T) {
	site := newSite(t)
	r, err := render.New(site, render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	e := site.Entry("/guides/getting-started")
	html := renderString(t, func(b io.Writer) error { return r.Entry(b, e) })

	for _, want := range []string{
		"Getting Started",
		"On this page",
		`href="#install"`,
		"Linked from",
		`class="wikilink" href="/entries/connection-account"`,
		`class="callout callout--note"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("entry page missing %q", want)
		}
	}
}

func TestRenderer_searchPageShowsHitsAndEmptyState(t *testing.T) {
	site := newSite(t)
	r, err := render.New(site, render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	hits, err := site.Search(context.Background(), "connection", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	html := renderString(t, func(b io.Writer) error { return r.Search(b, "connection", hits) })

	if !strings.Contains(html, `value="connection"`) || !strings.Contains(html, "Connection Account") {
		t.Errorf("search page missing query or hit: %.300q", html)
	}

	empty := renderString(t, func(b io.Writer) error { return r.Search(b, "zzz", nil) })
	if !strings.Contains(empty, "No results") {
		t.Errorf("empty search page missing empty state")
	}
}

type indexPayload struct {
	Docs []struct {
		ID      string `json:"id"`
		URL     string `json:"url"`
		Title   string `json:"title"`
		Summary string `json:"summary"`
		Aliases string `json:"aliases"`
		Tags    string `json:"tags"`
		Infobox string `json:"infobox"`
		Body    string `json:"body"`
	} `json:"docs"`
}

func TestRenderer_searchIndexJSONCarriesThePaletteFields(t *testing.T) {
	r := newRenderer(t, render.Options{})

	body, err := r.SearchIndexJSON()
	if err != nil {
		t.Fatalf("SearchIndexJSON: %v", err)
	}

	var payload indexPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("SearchIndexJSON is not valid JSON: %v", err)
	}

	if len(payload.Docs) == 0 {
		t.Fatal("search index has no docs")
	}

	doc := payload.Docs[0]
	if doc.ID == "" || doc.Title == "" || doc.URL == "" {
		t.Errorf("doc missing id/title/url: %+v", doc)
	}

	// Serve mode emits bare slugs.
	if strings.HasSuffix(doc.URL, "/") && doc.URL != "/" {
		t.Errorf("serve URL = %q, want a bare slug", doc.URL)
	}

}

func TestRenderer_searchIndexJSONStaticURLsAndBudget(t *testing.T) {
	r := newRenderer(t, render.Options{StaticURLs: true, IndexBudget: 1024})

	body, err := r.SearchIndexJSON()
	if err != nil {
		t.Fatalf("SearchIndexJSON: %v", err)
	}

	if len(body) > 1024 {
		t.Errorf("search index = %d bytes, want <= the 1024 budget", len(body))
	}

	var payload indexPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	for _, doc := range payload.Docs {
		if doc.URL != "/" && !strings.HasSuffix(doc.URL, "/") {
			t.Errorf("static URL = %q, want directory style", doc.URL)
		}
	}
}

func TestRenderer_statsPageRendersTheCompleteStats(t *testing.T) {
	r := newRenderer(t, render.Options{})

	if !r.HasPage(render.StatsPage) {
		t.Fatalf("HasPage(%q) = false, want true for the fixture theme", render.StatsPage)
	}

	html := renderString(t, r.Stats)

	for _, want := range []string{
		"<title>Stats · Docs</title>",
		"<h1>Stats</h1>",
		"4 entries", // the fixture corpus
		"1 verified · 1 expired · 2 unverified",
		"2 authors",     // @jorb and @org/platform
		"@org/platform", // owner leaderboard
		"@jorb",
		"Stale Notes",      // expired page
		"days stale",       // expired pages carry staleness
		"Nowhere Land",     // wanted/red-link target
		`class="verified"`, // freshness bar segments
		`class="expired"`,
		`class="unverified"`,
		"Built with hex/site", // BaseView still applied
	} {
		if !strings.Contains(html, want) {
			t.Errorf("stats page missing %q: %.600q", want, html)
		}
	}

	// The pre-rendered bar fills the renderer's default width (24 cells); a
	// silent width regression would otherwise pass unnoticed.
	if cells := strings.Count(html, "━") + strings.Count(html, "╺"); cells != 24 {
		t.Errorf("freshness bar cells = %d, want 24", cells)
	}
}

func TestRenderer_statsPageRendersAnEmptyCorpus(t *testing.T) {
	site := buildSite(t, fstest.MapFS{})

	r, err := render.New(site, render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.Stats)

	for _, want := range []string{"0 entries", "0 tags", "0 links", "0 red links", "No maintenance signals yet."} {
		if !strings.Contains(html, want) {
			t.Errorf("empty stats page missing %q: %.600q", want, html)
		}
	}

	// Empty buckets hide their whole section instead of rendering an empty
	// list or a zeroed meter.
	for _, unwanted := range []string{`class="stats-freshness"`, `class="stats-expired"`, `class="stats-owners"`, `class="stats-wanted"`} {
		if strings.Contains(html, unwanted) {
			t.Errorf("empty stats page rendered %q: %.600q", unwanted, html)
		}
	}
}

func TestRenderer_statsPageHidesOnlyTheEmptySections(t *testing.T) {
	source := fstest.MapFS{
		"page.md": {Data: []byte("---\ntitle: Fresh Page\nverified_until: 2030-01-01\n---\n\nCurrent.\n")},
	}

	r, err := render.New(buildSite(t, source), render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.Stats)

	for _, want := range []string{`class="stats-freshness"`, "1 verified", "100% fresh"} {
		if !strings.Contains(html, want) {
			t.Errorf("stats page missing %q: %.600q", want, html)
		}
	}

	for _, unwanted := range []string{`class="stats-expired"`, `class="stats-owners"`, `class="stats-wanted"`, "No maintenance signals yet."} {
		if strings.Contains(html, unwanted) {
			t.Errorf("stats page rendered %q without data: %.600q", unwanted, html)
		}
	}
}

func TestRenderer_statsPageHonoursAThemeOverride(t *testing.T) {
	brand, err := theme.FromDirectory(os.DirFS("testdata/theme-brand-stats"))
	if err != nil {
		t.Fatalf("brand stats theme: %v", err)
	}

	r, err := render.New(newSite(t), render.Options{Theme: theme.Overlay(mustTheme(t), brand)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.Stats)

	if !strings.Contains(html, `id="brand-stats"`) || !strings.Contains(html, "4 entries by hand") {
		t.Errorf("theme stats override not rendered: %.300q", html)
	}
}

func TestRenderer_statsPageNeedsAThemeTemplate(t *testing.T) {
	// A theme without stats.html: HasPage is honest, Stats refuses instead of
	// rendering a half page, and the graph names no stats node.
	bare := theme.FromFS(fstest.MapFS{}, nil, theme.WithName("bare"))

	r, err := render.New(newSite(t), render.Options{Theme: bare})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	if r.HasPage(render.StatsPage) {
		t.Errorf("HasPage(%q) = true for a theme without the template", render.StatsPage)
	}

	var buf bytes.Buffer
	if err := r.Stats(&buf); err == nil {
		t.Error("Stats without a stats template = nil error, want rejection")
	}

	if buf.Len() != 0 {
		t.Errorf("Stats wrote %d bytes without a stats template, want 0", buf.Len())
	}

	for _, node := range r.Graph().Nodes {
		if node.Slug == render.StatsSlug {
			t.Errorf("graph names %q for a theme that cannot render it", render.StatsSlug)
		}
	}
}

func TestRenderer_statsPageIsAGraphNodeButNotASearchDocument(t *testing.T) {
	r := newRenderer(t, render.Options{})

	graph := r.Graph()

	found := false
	for _, node := range graph.Nodes {
		if node.Slug != render.StatsSlug {
			continue
		}

		found = true

		if node.Title != "Stats" {
			t.Errorf("stats graph node title = %q, want Stats", node.Title)
		}
	}

	if !found {
		t.Errorf("graph nodes missing %q: %+v", render.StatsSlug, graph.Nodes)
	}

	for _, link := range graph.Links {
		if link.Source == render.StatsSlug || link.Target == render.StatsSlug {
			t.Errorf("stats route gained a link edge: %+v", link)
		}
	}

	body, err := r.SearchIndexJSON()
	if err != nil {
		t.Fatalf("SearchIndexJSON: %v", err)
	}

	var payload indexPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	for _, doc := range payload.Docs {
		if doc.ID == render.StatsSlug || doc.URL == render.StatsSlug || doc.Title == "Stats" {
			t.Errorf("search index carries the stats page as a document: %+v", doc)
		}
	}
}

func TestRenderer_notFoundAndAuxiliaryPages(t *testing.T) {
	r := newRenderer(t, render.Options{})

	if html := renderString(t, r.NotFound); !strings.Contains(html, "Not found") {
		t.Error("404 page missing heading")
	}

	if html := renderString(t, r.Tags); !strings.Contains(html, "setup") {
		t.Error("tags page missing a tag")
	}

	if html := renderString(t, r.Lexicon); !strings.Contains(html, "All pages") {
		t.Error("lexicon page missing heading")
	}

	sec, ok := newSite(t).Section("guides")
	if !ok {
		t.Fatal("guides section missing")
	}

	if html := renderString(t, func(b io.Writer) error { return r.Section(b, sec) }); !strings.Contains(html, "Getting Started") {
		t.Error("section page missing its entry")
	}

	if html := renderString(t, func(b io.Writer) error { return r.Tag(b, site.Tag{Display: "setup", Slug: "setup"}) }); !strings.Contains(html, "Tag: setup") {
		t.Error("tag page missing heading")
	}
}

func TestRenderer_serverErrorRendersThemedPageWithBaseView(t *testing.T) {
	r, err := render.New(newSite(t), render.Options{Theme: theme.Overlay(mustTheme(t), mustErrorTheme(t))})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	if !r.HasPage("500") {
		t.Fatal(`HasPage("500") = false, want true for a theme with a 500 template`)
	}

	html := renderString(t, func(w io.Writer) error { return r.ServerError(w, http.StatusInternalServerError) })

	for _, want := range []string{
		"<title>Internal server error · Docs</title>",
		"Something went wrong",
		"status 500",
		`<a class="brand" href="/">Docs</a>`, // site identity
		":root{",                             // design tokens
		"<a href=\"/guides/\">Guides</a>",    // nav sections
	} {
		if !strings.Contains(html, want) {
			t.Errorf("themed 500 missing %q", want)
		}
	}
}

func TestRenderer_hasPageReportsThemesWithoutThePage(t *testing.T) {
	r := newRenderer(t, render.Options{}) // the base fixture ships no 500 page

	if r.HasPage("500") {
		t.Error(`HasPage("500") = true for a theme without the page`)
	}

	if !r.HasPage("notfound") {
		t.Error(`HasPage("notfound") = false for the fixture theme`)
	}

	var buf bytes.Buffer
	if err := r.ServerError(&buf, http.StatusInternalServerError); err == nil {
		t.Error("ServerError without a 500 template = nil error, want rejection")
	}

	if buf.Len() != 0 {
		t.Errorf("ServerError wrote %d bytes without a 500 template, want 0", buf.Len())
	}
}

func TestNew_requiresATheme(t *testing.T) {
	if _, err := render.New(newSite(t), render.Options{}); err == nil {
		t.Error("render.New without Theme = nil error, want rejection")
	}
}

func TestRenderer_loadsJadeAliasTemplatesThroughTheViewEngine(t *testing.T) {
	// .jade remains a compatibility alias: a brand theme may ship .jade
	// pages and include .jade partials through the FS-aware compiler.
	r, err := render.New(newSite(t), render.Options{Theme: scriptTheme(t, "testdata/theme-jade-alias")})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.NotFound)

	for _, want := range []string{"Not found in jade", "Jade alias include."} {
		if !strings.Contains(html, want) {
			t.Errorf("jade alias output missing %q: %.300q", want, html)
		}
	}
}

func TestRenderer_compilesPugTemplatesOverMergedThemeOverlayFS(t *testing.T) {
	// The base layer supplies the Pug layout and a base footer partial; the
	// brand layer supplies a loop-bearing index page that extends the base
	// layout and overrides the footer. Both are only reachable if the
	// compiler resolves include/extends through the merged theme overlay FS.
	base := scriptTheme(t, "testdata/theme-pug-base")
	brand := scriptTheme(t, "testdata/theme-pug-brand")

	built, err := site.Build(context.Background(), site.Options{
		Source: contentFS(t),
		Sections: []site.Section{
			{Name: "guides", Prefix: "/guides/", Title: "Guides"},
			{Name: "entries", Prefix: "/entries/", Title: "Entries"},
		},
		Info: site.SiteInfo{Title: "Docs", Description: "Everything"},
		Now:  func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	t.Cleanup(func() { _ = built.Close() })

	r, err := render.New(built, render.Options{Theme: theme.Overlay(base, brand)})
	if err != nil {
		t.Fatalf("render.New overlay: %v", err)
	}

	html := renderString(t, r.Index)

	for _, want := range []string{
		"<!DOCTYPE html>",
		"<title>Docs</title>",
		"Shell layout",
		"Brand footer",
		`<li class="section" data-name="guides">`,
		`<li class="section" data-name="entries">`,
		"<h2>Guides</h2>",
		"<h2>Entries</h2>",
		`<li class="entry">Getting Started</li>`,
		`<li class="entry">Connection Account</li>`,
		`<li class="entry">Red Link</li>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("overlay pug index missing %q: %.800q", want, html)
		}
	}

	if strings.Contains(html, "Base footer") {
		t.Errorf("base footer rendered instead of the brand overlay: %.400q", html)
	}
}

func TestRenderer_themeOverlayMergesTemplatesTokensAndFuncs(t *testing.T) {
	templates, err := fs.Sub(testdataFS, "testdata/theme-brand-overlay/templates")
	if err != nil {
		t.Fatalf("sub overlay template fixture: %v", err)
	}

	brand := theme.FromFS(
		templates,
		nil,
		theme.WithName("brand"),
		theme.WithTokens(theme.Tokens{ColorBackground: "#101010"}),
		theme.WithFuncs(template.FuncMap{
			"brandify": func(s string) string { return "BRAND " + s },
		}),
	)

	r, err := render.New(newSite(t), render.Options{Theme: theme.Overlay(mustTheme(t), brand)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.NotFound)

	for _, want := range []string{"<h1>BRAND Not found</h1>", "<p>Docs</p>", "--hex-color-bg:#101010;"} {
		if !strings.Contains(html, want) {
			t.Errorf("overlay output missing %q: %.400q", want, html)
		}
	}

	// The base theme's other pages remain available under the merged FS.
	if !r.HasPage("index") {
		t.Error(`HasPage("index") = false, want the base theme page`)
	}
}

func TestRenderer_pageNamesAndHasPageContract(t *testing.T) {
	pages := []string{
		"index", "entry", "section", "tag", "tags", "lexicon", "stats", "api",
		"search", "notfound", "500", "partials/search-results",
	}

	complete, err := render.New(newSite(t), render.Options{Theme: theme.Overlay(mustTheme(t), mustErrorTheme(t))})
	if err != nil {
		t.Fatalf("render.New complete theme: %v", err)
	}

	for _, page := range pages {
		if !complete.HasPage(page) {
			t.Errorf("HasPage(%q) = false for the complete fixture theme", page)
		}
	}

	bare := theme.FromFS(fstest.MapFS{}, nil, theme.WithName("bare"))

	r, err := render.New(newSite(t), render.Options{Theme: bare})
	if err != nil {
		t.Fatalf("render.New bare theme: %v", err)
	}

	for _, page := range pages {
		if r.HasPage(page) {
			t.Errorf("HasPage(%q) = true for a theme without templates", page)
		}
	}

	if r.HasPage("unknown") {
		t.Error(`HasPage("unknown") = true, want false`)
	}
}

func TestRenderer_apiPageRendersConfiguredSpecAndShowsNavTab(t *testing.T) {
	s := newSiteWithAPI(t, site.API{
		SpecURL:  "/api/openapi.json",
		Spec:     []byte(`{"openapi":"3.1.0"}`),
		SpecName: "openapi.json",
	})

	r, err := render.New(s, render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	if !r.HasPage(render.APIPage) {
		t.Fatalf("HasPage(%q) = false, want true for the fixture theme", render.APIPage)
	}

	page := renderString(t, r.API)
	for _, want := range []string{
		"<h1>API</h1>",
		`data-spec-url="/api/openapi.json"`,
		`href="/assets/css/api.css"`,
		`src="/assets/js/api.js"`,
		`href="/api"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("API page missing %q: %.500q", want, page)
		}
	}

	for _, unwanted := range []string{"cdn.", "unpkg.com", "jsdelivr"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("API page relies on a CDN %q: %.400q", unwanted, page)
		}
	}

	index := renderString(t, r.Index)
	if !strings.Contains(index, `href="/api"`) {
		t.Errorf("configured API tab missing from the index nav: %.500q", index)
	}

	graph := r.Graph()
	found := false
	for _, node := range graph.Nodes {
		if node.Slug == render.APISlug {
			found = true

			if node.Title != "API" {
				t.Errorf("API graph node title = %q, want API", node.Title)
			}
		}
	}

	if !found {
		t.Errorf("graph missing the configured %q node: %+v", render.APISlug, graph.Nodes)
	}

	payload := renderString(t, func(w io.Writer) error {
		body, err := r.SearchIndexJSON()
		if err != nil {
			return err
		}

		_, err = w.Write(body)

		return err
	})

	if strings.Contains(payload, `"/api"`) {
		t.Errorf("API page leaked into the search index: %.300q", payload)
	}
}

func TestRenderer_apiPageAndNavTabAreHiddenWhenUnconfigured(t *testing.T) {
	r := newRenderer(t, render.Options{})

	index := renderString(t, r.Index)
	if strings.Contains(index, `href="/api"`) {
		t.Errorf("unconfigured site rendered an API nav tab: %.500q", index)
	}

	var buf bytes.Buffer
	if err := r.API(&buf); err == nil {
		t.Error("API without a configured spec = nil error, want rejection")
	}

	if buf.Len() != 0 {
		t.Errorf("API without a configured spec wrote %d bytes, want 0", buf.Len())
	}

	for _, node := range r.Graph().Nodes {
		if node.Slug == render.APISlug {
			t.Errorf("unconfigured site named %q in the graph", render.APISlug)
		}
	}
}

func TestRenderer_apiTabIsHiddenWhenTheThemeHasNoAPITemplate(t *testing.T) {
	s := newSiteWithAPI(t, site.API{SpecURL: "/api/openapi.json", SpecName: "openapi.json", Spec: []byte("{}")})

	templates := fstest.MapFS{
		"index.html": {Data: []byte(`{{define "index"}}{{if .API.Enabled}}API{{else}}NOAPI{{end}}{{end}}`)},
	}

	r, err := render.New(s, render.Options{Theme: theme.FromFS(templates, nil, theme.WithName("minimal"))})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	if r.HasPage(render.APIPage) {
		t.Errorf("HasPage(%q) = true for a theme without api.html", render.APIPage)
	}

	if html := renderString(t, r.Index); !strings.Contains(html, "NOAPI") {
		t.Errorf("index exposed the API tab without an api template: %.200q", html)
	}

	var buf bytes.Buffer
	if err := r.API(&buf); err == nil {
		t.Error("API with a theme lacking api.html = nil error, want rejection")
	}
}

func TestRenderer_searchFragmentRendersOnlyResults(t *testing.T) {
	s := newSite(t)

	r, err := render.New(s, render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	hits, err := s.Search(context.Background(), "connection", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	frag := renderString(t, func(w io.Writer) error { return r.SearchFragment(w, "connection", hits) })

	for _, want := range []string{`class="entry-list search-results"`, "Connection Account"} {
		if !strings.Contains(frag, want) {
			t.Errorf("search fragment missing %q: %.300q", want, frag)
		}
	}

	for _, unwanted := range []string{"<!doctype html", "<h1>Search</h1>", "site-header"} {
		if strings.Contains(frag, unwanted) {
			t.Errorf("search fragment rendered page chrome %q: %.300q", unwanted, frag)
		}
	}

	empty := renderString(t, func(w io.Writer) error { return r.SearchFragment(w, "zzz", nil) })
	if !strings.Contains(empty, "No results for") {
		t.Errorf("empty search fragment missing its empty state: %.200q", empty)
	}
}

func TestRenderer_rootDataIsAnExplicitMapWithoutReflection(t *testing.T) {
	templates, err := fs.Sub(testdataFS, "testdata/theme-root-kind/templates")
	if err != nil {
		t.Fatalf("sub root-kind fixture: %v", err)
	}

	brand := theme.FromFS(
		templates,
		nil,
		theme.WithName("root-kind"),
		theme.WithFuncs(template.FuncMap{
			"rootKind": func(v any) string {
				if _, ok := v.(map[string]any); ok {
					return "map"
				}

				return "other"
			},
		}),
	)

	r, err := render.New(newSite(t), render.Options{Theme: theme.Overlay(mustTheme(t), brand)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.NotFound)
	if !strings.HasPrefix(html, "map|Not found|Docs") {
		t.Errorf("root data = %.120q, want an explicit map root with view-model keys", html)
	}
}

func TestRenderer_assetResolutionUsesResolvedPrefixWithoutHardcodedFallback(t *testing.T) {
	explicit, err := render.New(newSite(t), render.Options{Theme: mustTheme(t), AssetPrefix: "/static/"})
	if err != nil {
		t.Fatalf("render.New explicit prefix: %v", err)
	}

	html := renderString(t, explicit.NotFound)
	if !strings.Contains(html, `href="/static/wiki.css"`) || strings.Contains(html, `href="/assets/wiki.css"`) {
		t.Errorf("AssetPrefix /static/ did not reach templates: %.400q", html)
	}

	defaults, err := render.New(newSite(t), render.Options{Theme: mustTheme(t)})
	if err != nil {
		t.Fatalf("render.New default prefix: %v", err)
	}

	if got := renderString(t, defaults.NotFound); !strings.Contains(got, `href="/assets/wiki.css"`) {
		t.Errorf("default asset URL did not use asset.DefaultPrefix: %.300q", got)
	}

	funcOverrides, err := render.New(newSite(t), render.Options{
		Theme:       mustTheme(t),
		AssetPrefix: "/static/",
		Asset:       func(name string) string { return "/cdn/" + strings.TrimPrefix(name, "/") },
	})
	if err != nil {
		t.Fatalf("render.New explicit Asset: %v", err)
	}

	if got := renderString(t, funcOverrides.NotFound); !strings.Contains(got, `href="/cdn/wiki.css"`) {
		t.Errorf("explicit Asset func did not win over AssetPrefix: %.300q", got)
	}
}

// mustTheme loads the fixture theme used by renderer tests.
func mustTheme(t *testing.T) theme.Theme {
	t.Helper()

	th, err := theme.FromDirectory(os.DirFS("testdata/theme"))
	if err != nil {
		t.Fatalf("fixture theme: %v", err)
	}

	return th
}

// mustErrorTheme loads the 500-page overlay used to opt a fixture theme into
// themed server errors without changing testdata/theme's other tests.
func mustErrorTheme(t *testing.T) theme.Theme {
	t.Helper()

	th, err := theme.FromDirectory(os.DirFS("testdata/theme500"))
	if err != nil {
		t.Fatalf("500 fixture theme: %v", err)
	}

	return th
}

func scriptTheme(t *testing.T, dir string) theme.Theme {
	t.Helper()

	th, err := theme.FromDirectory(os.DirFS(dir))
	if err != nil {
		t.Fatalf("theme fixture %s: %v", dir, err)
	}

	return th
}

func TestRenderer_loadsThemeTemplateScriptsAcrossLanguages(t *testing.T) {
	r, err := render.New(newSite(t), render.Options{Theme: scriptTheme(t, "testdata/theme-scripts")})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	t.Cleanup(func() { _ = r.Close() })

	index := renderString(t, r.Index)
	for _, want := range []string{"<h1>site:Docs</h1>", "BaseBrand|base-only|teal-badge|fennel-badge"} {
		if !strings.Contains(index, want) {
			t.Errorf("index output missing %q: %.400q", want, index)
		}
	}

	entry := renderString(t, func(w io.Writer) error { return r.Entry(w, newSite(t).Entry("/guides/getting-started")) })
	if !strings.Contains(entry, "site:Getting Started|BaseBrand") {
		t.Errorf("entry output missing script func/data: %.400q", entry)
	}

	fragment := renderString(t, func(w io.Writer) error { return r.SearchFragment(w, "q", nil) })
	if !strings.Contains(fragment, "partial-only|PartialBrand|site:in") {
		t.Errorf("partial scope output missing inherited/shadowed exports: %.400q", fragment)
	}

	if strings.Contains(fragment, "BaseBrand") {
		t.Errorf("partial scope did not shadow the root brand data: %.400q", fragment)
	}
}

func TestRenderer_resolvesThemeScriptsThroughTheMergedOverlayFS(t *testing.T) {
	base := scriptTheme(t, "testdata/theme-scripts")
	brand := scriptTheme(t, "testdata/theme-scripts-brand")

	r, err := render.New(newSite(t), render.Options{Theme: theme.Overlay(base, brand)})
	if err != nil {
		t.Fatalf("render.New overlay: %v", err)
	}

	t.Cleanup(func() { _ = r.Close() })

	index := renderString(t, r.Index)
	for _, want := range []string{"<h1>brand:Docs</h1>", "BrandBrand|base-only|teal-badge|fennel-badge"} {
		if !strings.Contains(index, want) {
			t.Errorf("overlay index output missing %q: %.400q", want, index)
		}
	}

	notfound := renderString(t, r.NotFound)
	for _, want := range []string{"Brand Not Found", "brand:missing|brand-only|base-only|teal-badge|fennel-badge"} {
		if !strings.Contains(notfound, want) {
			t.Errorf("overlay notfound output missing %q: %.400q", want, notfound)
		}
	}

	if strings.Contains(index, "BaseBrand") {
		t.Errorf("brand script override did not replace base helper: %.400q", index)
	}
}

func TestRenderer_pugTemplatesCallThemeScriptFuncsAndData(t *testing.T) {
	r, err := render.New(newSite(t), render.Options{Theme: scriptTheme(t, "testdata/theme-scripts-pug")})
	if err != nil {
		t.Fatalf("render.New pug scripts: %v", err)
	}

	t.Cleanup(func() { _ = r.Close() })

	out := renderString(t, r.NotFound)
	for _, want := range []string{"Not found", "pug-script:world", "PugBrand", "<p>3</p>"} {
		if !strings.Contains(out, want) {
			t.Errorf("pug output missing %q: %.400q", want, out)
		}
	}
}

func TestRenderer_themeScriptFuncsAreSafeForConcurrentRenders(t *testing.T) {
	r, err := render.New(newSite(t), render.Options{Theme: scriptTheme(t, "testdata/theme-scripts")})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	defer func() { _ = r.Close() }()

	const (
		goroutines = 12
		iterations = 20
	)

	var wg sync.WaitGroup

	errs := make(chan error, goroutines*iterations)

	for range goroutines {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range iterations {
				var buf bytes.Buffer

				if err := r.Index(&buf); err != nil {
					errs <- err

					return
				}

				if !strings.Contains(buf.String(), "BaseBrand|base-only|teal-badge|fennel-badge") {
					errs <- fmt.Errorf("concurrent output missing script export: %q", buf.String())

					return
				}
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}

	if err := r.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
}

func TestRenderer_reportsThemeScriptErrorsBeforeTemplateParsing(t *testing.T) {
	_, err := render.New(newSite(t), render.Options{Theme: scriptTheme(t, "testdata/theme-scripts-bad")})
	if err == nil || !strings.Contains(err.Error(), "broken.lua") {
		t.Fatalf("render.New with a broken theme script = %v, want an error naming broken.lua", err)
	}
}
