package render_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jordanbrauer/hex/wiki"
	"github.com/jordanbrauer/hex/wiki/render"
	"github.com/jordanbrauer/hex/wiki/theme"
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

func newSite(t *testing.T) *wiki.Site {
	t.Helper()

	s, err := wiki.Build(context.Background(), wiki.Options{
		Source:   contentFS(t),
		Sections: []wiki.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
		Info:     wiki.SiteInfo{Title: "Docs", Description: "Everything"},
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
	opts.Theme = theme.Default()
	opts.Now = func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) }

	r, err := render.New(site, opts)
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	return r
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
		"Built with hex/wiki",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("index page missing %q", want)
		}
	}
}

func TestRenderer_entryRendersBodyTOCAndBacklinks(t *testing.T) {
	site := newSite(t)
	r, err := render.New(site, render.Options{Theme: theme.Default()})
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

func TestRenderer_assetsAreHashedInProductionAndPlainInDev(t *testing.T) {
	prod := newRenderer(t, render.Options{})
	dev := newRenderer(t, render.Options{Dev: true})

	prodURL := prod.AssetURL("theme.css")
	devURL := dev.AssetURL("theme.css")

	if !strings.HasPrefix(prodURL, "/assets/theme.") || strings.HasSuffix(prodURL, "/theme.css") {
		t.Errorf("production asset URL = %q, want a hashed name", prodURL)
	}

	if devURL != "/assets/theme.css" {
		t.Errorf("dev asset URL = %q, want the plain name", devURL)
	}

	// The hashed URL serves the bytes with immutable caching.
	rec := httptest.NewRecorder()
	prod.AssetHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prodURL, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", prodURL, rec.Code)
	}

	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("prod Cache-Control = %q, want immutable", cc)
	}

	// Dev serves no-cache.
	rec = httptest.NewRecorder()
	dev.AssetHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, devURL, nil))

	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("dev Cache-Control = %q, want no-cache", cc)
	}

	// Unknown assets 404.
	rec = httptest.NewRecorder()
	prod.AssetHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/nope.css", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown asset = %d, want 404", rec.Code)
	}
}

func TestRenderer_searchPageShowsHitsAndEmptyState(t *testing.T) {
	site := newSite(t)
	r, err := render.New(site, render.Options{Theme: theme.Default()})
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

func TestRenderer_themeAssetsOverrideBuiltinFrontend(t *testing.T) {
	custom := theme.FromFS(
		fstest.MapFS{
			"notfound.html": {Data: []byte(`{{define "notfound"}}x{{end}}`)},
		},
		fstest.MapFS{
			"search.js": {Data: []byte("// custom palette")},
		},
	)

	r, err := render.New(newSite(t), render.Options{Theme: theme.Overlay(theme.Default(), custom)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	url := r.AssetURL("search.js")

	rec := httptest.NewRecorder()
	r.AssetHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))

	if !strings.Contains(rec.Body.String(), "custom palette") {
		t.Errorf("theme search.js did not override the builtin: %.120q", rec.Body.String())
	}

	// The vendored engine asset is still present from the builtins.
	rec = httptest.NewRecorder()
	r.AssetHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, r.AssetURL("vendor/flexsearch.bundle.min.js"), nil))

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "FlexSearch") {
		t.Errorf("vendored flexsearch asset missing or wrong: %d", rec.Code)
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

	if html := renderString(t, func(b io.Writer) error { return r.Tag(b, wiki.Tag{Display: "setup", Slug: "setup"}) }); !strings.Contains(html, "Tag: setup") {
		t.Error("tag page missing heading")
	}
}

func TestNew_requiresATheme(t *testing.T) {
	if _, err := render.New(newSite(t), render.Options{}); err == nil {
		t.Error("render.New without Theme = nil error, want rejection")
	}
}

func TestRenderer_loadsJadeTemplatesThroughTheViewEngine(t *testing.T) {
	// A brand theme may ship Jade sources; hex/view transpiles them through
	// its preprocessor seam. (Jade's upstream `each` is broken in v1.1.3,
	// so loop-bearing templates stay html/template for now.)
	brand := theme.FromFS(
		fstest.MapFS{
			"notfound.jade": {Data: []byte("h1 Not found in jade\np Try the search page.\n")},
		},
		nil,
		theme.WithName("jade-brand"),
	)

	site := newSite(t)

	r, err := render.New(site, render.Options{Theme: theme.Overlay(theme.Default(), brand)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.NotFound)

	if !strings.Contains(html, "Not found in jade") {
		t.Errorf("jade override not rendered: %.300q", html)
	}
}
