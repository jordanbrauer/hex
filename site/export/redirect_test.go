package export_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/export"
)

// exportRedirectFixture exports the redirect content fixture and returns the
// output directory plus a reader for its files.
func exportRedirectFixture(t *testing.T, tweak ...func(*export.Options)) (string, func(string) string) {
	t.Helper()

	out := filepath.Join(t.TempDir(), "dist")

	opts := export.Options{
		Dir:      "testdata/redirect-content",
		Out:      out,
		Title:    "Redirect Docs",
		ThemeDir: fixtureTheme,
	}

	for _, fn := range tweak {
		fn(&opts)
	}

	err := export.Export(context.Background(), opts)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}

	read := func(rel string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(out, rel)) //nolint:gosec // G304: path is built by the test itself
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}

		return string(data)
	}

	return out, read
}

func TestExport_writesStaticRedirectArtifactsForMovedPages(t *testing.T) {
	_, read := exportRedirectFixture(t)

	for _, rel := range []string{"install/index.html", "guides/legacy-install/index.html"} {
		body := read(rel)

		for _, want := range []string{
			`<meta http-equiv="refresh" content="0; url=/guides/install/">`,
			`<link rel="canonical" href="/guides/install/">`,
			`<meta name="robots" content="noindex">`,
			`<a href="/guides/install/">`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing %q: %.400q", rel, want, body)
			}
		}

		// A redirect artifact is a standalone document, not a themed content
		// page: no site chrome, no rendered entry body.
		if strings.Contains(body, "site-header") || strings.Contains(body, "<h1>") {
			t.Errorf("%s is themed content, not a redirect stub: %.400q", rel, body)
		}
	}

	// The live page keeps its own artifact.
	if body := read("guides/install/index.html"); !strings.Contains(body, "site-header") || !strings.Contains(body, "Install") {
		t.Errorf("guides/install/index.html is not the rendered entry: %.400q", body)
	}
}

func TestExport_redirectArtifactsFollowProgrammaticSectionTargets(t *testing.T) {
	_, read := exportRedirectFixture(t, func(opts *export.Options) {
		opts.Redirects = []site.Redirect{{From: "/old-guides", To: "/guides/"}}
	})

	body := read("old-guides/index.html")

	for _, want := range []string{
		`<meta http-equiv="refresh" content="0; url=/guides/">`,
		`<link rel="canonical" href="/guides/">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("old-guides/index.html missing %q: %.400q", want, body)
		}
	}
}

func TestExport_redirectSourcesStayOutOfTheContentPayloads(t *testing.T) {
	_, read := exportRedirectFixture(t)

	index := read("search-index.json")
	if strings.Contains(index, `"id":"/install"`) || strings.Contains(index, "legacy-install") {
		t.Errorf("search-index.json contains a redirect source: %.400q", index)
	}

	if !strings.Contains(index, `"id":"/guides/install"`) {
		t.Errorf("search-index.json missing the target entry: %.400q", index)
	}

	graph := read("graph.json")
	if strings.Contains(graph, "legacy-install") || strings.Contains(graph, `"slug":"/install"`) {
		t.Errorf("graph.json contains a redirect source: %.400q", graph)
	}

	// No tag or lexicon entry was invented for a redirect.
	if lex := read("lexicon/index.html"); strings.Contains(lex, "legacy-install") {
		t.Errorf("lexicon lists a redirect source: %.400q", lex)
	}
}
