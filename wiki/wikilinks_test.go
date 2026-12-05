package wiki_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex/content"
	"github.com/jordanbrauer/hex/wiki"
)

//go:embed testdata
var testdataFS embed.FS

func sub(t *testing.T, dir string) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("sub testdata/%s: %v", dir, err)
	}

	return s
}

// renderFixture loads exactly one fixture through hex/content with the
// given extenders, proving they compose through the Markdown.Extensions
// seam.
func renderFixture(t *testing.T, name string, resolver wiki.LinkResolver, rec *wiki.LinkRecorder) content.Page {
	t.Helper()

	exts := []goldmark.Extender{wiki.Wikilinks(resolver, rec), wiki.Callouts()}

	ld := content.Loader{
		Source:  sub(t, "render"),
		Include: func(p string) bool { return p == name },
		Mark:    content.Markdown{GFM: true, Extensions: exts},
	}

	pages, err := ld.Load(context.Background())
	if err != nil {
		t.Fatalf("Load(%s): %v", name, err)
	}

	if len(pages) != 1 {
		t.Fatalf("loaded %d pages, want 1", len(pages))
	}

	return pages[0]
}

func resolverWith(entries ...struct {
	title, slug string
	aliases     []string
}) *wiki.Resolver {
	r := wiki.NewResolver()

	for _, e := range entries {
		r.Add(e.title, e.slug, e.aliases)
	}

	return r
}

func TestWikilinks_resolvedRendersAnchorAndRecordsOutgoing(t *testing.T) {
	r := wiki.NewResolver()
	r.Add("Getting Started", "/guides/getting-started", nil)

	rec := &wiki.LinkRecorder{}
	page := renderFixture(t, "wikilinks.md", r, rec)

	if !strings.Contains(string(page.HTML), `<a class="wikilink" href="/guides/getting-started">Getting Started</a>`) {
		t.Errorf("HTML missing resolved wikilink anchor: %.400q", page.HTML)
	}

	if len(rec.Outgoing) != 1 || rec.Outgoing[0] != "/guides/getting-started" {
		t.Errorf("Outgoing = %v, want the resolved slug", rec.Outgoing)
	}
}

func TestWikilinks_unresolvedRendersRedLinkAndRecordsMissing(t *testing.T) {
	rec := &wiki.LinkRecorder{}
	page := renderFixture(t, "wikilinks.md", wiki.NewResolver(), rec)

	if !strings.Contains(string(page.HTML), `<span class="wikilink wikilink--missing">`) {
		t.Errorf("HTML missing red-link span: %.400q", page.HTML)
	}

	want := []string{"Getting Started", "Connection Account", "Nowhere Page"}
	if len(rec.Missing) != len(want) {
		t.Fatalf("Missing = %v, want %v", rec.Missing, want)
	}

	for i, m := range want {
		if rec.Missing[i] != m {
			t.Errorf("Missing[%d] = %q, want %q", i, rec.Missing[i], m)
		}
	}
}

func TestWikilinks_displayTextOverridesAndNormalizes(t *testing.T) {
	// "Connection-Account" normalizes against the title "Connection Account".
	r := wiki.NewResolver()
	r.Add("Connection Account", "/entries/connection-account", nil)

	rec := &wiki.LinkRecorder{}
	page := renderFixture(t, "wikilinks.md", r, rec)

	if !strings.Contains(string(page.HTML), `href="/entries/connection-account">the account guide</a>`) {
		t.Errorf("display text/normalization failed: %.400q", page.HTML)
	}
}

func TestResolver_matchesTitlesAliasesFullSlugAndTail(t *testing.T) {
	r := wiki.NewResolver()
	r.Add("Getting Started", "/guides/getting-started", []string{"Quickstart", "install"})

	cases := map[string]string{
		"Getting Started":         "/guides/getting-started",
		"getting started":         "/guides/getting-started",
		"Getting-Started":         "/guides/getting-started",
		"Quickstart":              "/guides/getting-started",
		"/guides/getting-started": "/guides/getting-started",
		"getting-started":         "/guides/getting-started",
	}

	for target, want := range cases {
		got, ok := r.Resolve(target)
		if !ok || got != want {
			t.Errorf("Resolve(%q) = (%q, %v), want (%q, true)", target, got, ok, want)
		}
	}

	if _, ok := r.Resolve("unknown page"); ok {
		t.Error("Resolve(unknown) matched, want miss")
	}
}

func TestWikilinks_notParsedInsideCodeSpans(t *testing.T) {
	r := wiki.NewResolver()
	r.Add("Not A Link", "/nope", nil)

	rec := &wiki.LinkRecorder{}
	page := renderFixture(t, "wikilinks.md", r, rec)

	if !strings.Contains(string(page.HTML), "<code>[[Not A Link]]</code>") {
		t.Errorf("code-span wikilink was parsed: %.400q", page.HTML)
	}

	if len(rec.Outgoing) != 0 {
		t.Errorf("Outgoing = %v, want none (code span must not resolve)", rec.Outgoing)
	}
}

func TestWikilinks_displayTextAppearsInPlainText(t *testing.T) {
	r := wiki.NewResolver()
	r.Add("Getting Started", "/guides/getting-started", nil)

	page := renderFixture(t, "wikilinks.md", r, &wiki.LinkRecorder{})

	if !strings.Contains(page.PlainText, "See Getting Started and the account guide.") {
		t.Errorf("PlainText missing wikilink display text: %.300q", page.PlainText)
	}

	if strings.Contains(page.PlainText, "Broken: [[") || strings.Contains(page.PlainText, "See [[") {
		t.Errorf("PlainText leaked wikilink syntax outside code spans: %.300q", page.PlainText)
	}
}

func TestLinkRecorder_resetClearsBetweenPages(t *testing.T) {
	rec := &wiki.LinkRecorder{}
	rec.Outgoing = []string{"/a"}
	rec.Missing = []string{"b"}

	rec.Reset()

	if len(rec.Outgoing) != 0 || len(rec.Missing) != 0 {
		t.Errorf("Reset left state: %v %v", rec.Outgoing, rec.Missing)
	}

	// After reset, recording works from scratch (dedupe maps rebuilt).
	rec.Reset()

	if rec.Outgoing != nil || rec.Missing != nil {
		t.Errorf("second Reset = %v %v, want nil", rec.Outgoing, rec.Missing)
	}
}

func TestCallouts_renderVariantsAndStripMarkers(t *testing.T) {
	page := renderFixture(t, "callouts.md", wiki.NewResolver(), nil)

	html := string(page.HTML)

	for _, want := range []string{
		`<div class="callout callout--note">`,
		`<div class="callout callout--warning">`,
		"Callouts are note blocks.",
		"Careful now",
		"Warnings exist too.",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q: %.500q", want, html)
		}
	}

	for _, leaked := range []string{"[!NOTE]", "[!warning]"} {
		if strings.Contains(html, leaked) {
			t.Errorf("HTML leaked callout marker %q: %.500q", leaked, html)
		}
	}

	// A blockquote without a marker stays a blockquote.
	if !strings.Contains(html, "<blockquote>") {
		t.Errorf("plain blockquote was transformed: %.500q", html)
	}

	if strings.Contains(page.PlainText, "[!NOTE]") {
		t.Errorf("PlainText leaked callout marker: %.300q", page.PlainText)
	}
}
