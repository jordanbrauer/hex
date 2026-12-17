package site_test

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site"
)

// TestHexDocs_builds builds hex's own documentation tree — the engine's
// definition of done (decision-7 / ADR-0022): the framework documents itself.
// It guards against engine changes that would break real-world content.
func TestHexDocs_builds(t *testing.T) {
	if _, err := os.Stat("../../docs/PLAN.md"); err == nil {
		t.Skip("unexpected legacy layout")
	}

	docs, err := fs.Sub(os.DirFS(".."), "docs")
	if err != nil {
		t.Skipf("docs tree unavailable: %v", err)
	}

	opts := site.Options{
		Source: docs,
		Sections: []site.Section{
			{Name: "adr", Prefix: "/adr/", Title: "ADR"},
			{Name: "man", Prefix: "/man/", Title: "Manpages"},
		},
		Info: site.SiteInfo{Title: "hex"},
	}

	built, err := site.Build(context.Background(), opts)
	if err != nil {
		t.Fatalf("Build(hex docs): %v", err)
	}

	defer func() { _ = built.Close() }()

	entries := built.Entries()

	if len(entries) < 20 {
		t.Fatalf("hex docs produced %d entries, want at least 20 (ADR + reference docs)", len(entries))
	}

	mustHave := []string{
		"/adr/0022-wiki-engine-in-framework",
		"/wiki/content/reference/lua/repl-hooks",
		"/wiki/content/operations/releasing",
	}

	bySlug := map[string]*site.Entry{}
	for _, e := range entries {
		bySlug[e.Slug] = e
	}

	for _, slug := range mustHave {
		e := bySlug[slug]
		if e == nil {
			t.Errorf("hex docs missing %s", slug)

			continue
		}

		if e.HTML == "" || e.Title == "" {
			t.Errorf("%s not rendered (title=%q, html=%d bytes)", slug, e.Title, len(e.HTML))
		}
	}

	// The ADR-0022 page must keep its substance: the record still names the
	// original package, and its body still describes the engine it landed.
	adr := bySlug["/adr/0022-wiki-engine-in-framework"]
	if adr != nil && !strings.Contains(adr.Text, "hex/wiki") {
		t.Errorf("ADR-0022 text missing the package name: %.200q", adr.Text)
	}

	if adr != nil && !strings.Contains(adr.Text, "ported zine core") {
		t.Errorf("ADR-0022 body missing its substance: %.200q", adr.Text)
	}

	// Search must find an ADR by its subject.
	hits, err := built.Search(context.Background(), "wikilinks", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	found := false

	for _, h := range hits {
		if strings.HasPrefix(h.Slug, "/adr/") {
			found = true
		}
	}

	if !found {
		t.Errorf("search for wikilinks did not hit an ADR: %+v", hits)
	}
}
