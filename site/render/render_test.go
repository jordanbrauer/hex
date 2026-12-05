package render_test

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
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

	s, err := site.Build(context.Background(), site.Options{
		Source:   contentFS(t),
		Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
		Info:     site.SiteInfo{Title: "Docs", Description: "Everything"},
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

// requireBuiltFrontend skips when the generated frontend bundle is absent —
// it is built by npm (CI/release), never committed (see assets/README.md).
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

	r, err := render.New(site, render.Options{Theme: theme.Overlay(mustTheme(t), brand)})
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	html := renderString(t, r.NotFound)

	if !strings.Contains(html, "Not found in jade") {
		t.Errorf("jade override not rendered: %.300q", html)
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
