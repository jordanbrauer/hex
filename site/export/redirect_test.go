package export_test

import (
	"context"
	"embed"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/export"
)

//go:embed testdata/site-redirects
var redirectConfigFixtures embed.FS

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

func TestExport_writesStaticRedirectArtifactsForSiteTomlDeclarations(t *testing.T) {
	_, read := exportRedirectFixture(t)

	cases := map[string]string{
		"old-guides/index.html":     "/guides/",
		"legacy/install/index.html": "/guides/install/",
	}

	for rel, target := range cases {
		body := read(rel)

		for _, want := range []string{
			`<meta http-equiv="refresh" content="0; url=` + target + `">`,
			`<link rel="canonical" href="` + target + `">`,
			`<meta name="robots" content="noindex">`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing %q: %.400q", rel, want, body)
			}
		}
	}
}

func TestExport_redirectArtifactsFollowProgrammaticSectionTargets(t *testing.T) {
	_, read := exportRedirectFixture(t, func(opts *export.Options) {
		opts.Redirects = []site.Redirect{{From: "/from-code", To: "/guides/"}}
	})

	body := read("from-code/index.html")

	for _, want := range []string{
		`<meta http-equiv="refresh" content="0; url=/guides/">`,
		`<link rel="canonical" href="/guides/">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("from-code/index.html missing %q: %.400q", want, body)
		}
	}
}

func TestExport_rejectsInvalidSiteTomlRedirects(t *testing.T) {
	cases := []struct {
		fixture string
		want    string
	}{
		{"duplicate.toml", "already declared"},
		{"frontmatter-collision.toml", "already declared"},
		{"collision.toml", "is the slug of"},
		{"section-collision.toml", "section landing"},
		{"missing-target.toml", "targets unknown route"},
		{"reserved.toml", "collides with the search page"},
		{"api-reserved.toml", "collides with the API docs page"},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			content := filepath.Join(t.TempDir(), "content")

			if err := copyTree("testdata/redirect-content", content); err != nil {
				t.Fatalf("copy fixture: %v", err)
			}

			body, err := redirectConfigFixtures.ReadFile("testdata/site-redirects/" + tc.fixture)
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}

			if err := os.WriteFile(filepath.Join(content, "site.toml"), body, 0o600); err != nil {
				t.Fatalf("write site.toml: %v", err)
			}

			out := filepath.Join(t.TempDir(), "dist")

			err = export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme})
			if err == nil {
				t.Fatalf("Export accepted invalid site.toml redirects (%s)", tc.fixture)
			}

			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Export error = %q, want %q", err, tc.want)
			}

			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Errorf("failed Export left an artifact behind (stat err = %v)", statErr)
			}
		})
	}
}

func TestExport_rejectsARedirectUnderTheConfiguredAssetPrefix(t *testing.T) {
	content := copyRedirectContent(t)
	writeRedirectSiteToml(t, content, "custom-asset-prefix-collision.toml")
	out := filepath.Join(t.TempDir(), "dist")

	err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme})
	if err == nil {
		t.Fatal("Export accepted a redirect under the configured asset prefix")
	}

	if !strings.Contains(err.Error(), "collides with the asset tree") {
		t.Errorf("Export error = %q, want an asset-tree collision", err)
	}

	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("failed Export left an artifact behind (stat err = %v)", statErr)
	}
}

func TestExport_honoursTheConfiguredAssetPrefix(t *testing.T) {
	content := copyRedirectContent(t)
	writeRedirectSiteToml(t, content, "custom-asset-prefix.toml")
	out := filepath.Join(t.TempDir(), "dist")

	if err := export.Export(context.Background(), export.Options{Dir: content, Out: out, ThemeDir: fixtureTheme}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	// The asset tree moved to /static/, while /assets/ is an ordinary
	// redirect route again and the exported stub sits under it.
	if css := readAsset(t, out, filepath.Join("static", "chroma.css")); !strings.Contains(css, ".chroma") {
		t.Errorf("static/chroma.css = %.80q, want the theme stylesheet", css)
	}

	if _, err := os.Stat(filepath.Join(out, "assets", "chroma.css")); !os.IsNotExist(err) {
		t.Errorf("asset leaked into the default assets directory (stat err = %v)", err)
	}

	index := readAsset(t, out, "index.html")
	if !strings.Contains(index, `href="/static/chroma.css"`) || strings.Contains(index, `href="/assets/chroma.css"`) {
		t.Errorf("index.html did not resolve asset URLs under /static/: %.300q", index)
	}

	stub := readAsset(t, out, filepath.Join("assets", "legacy", "index.html"))
	if !strings.Contains(stub, `content="0; url=/guides/install/"`) {
		t.Errorf("assets/legacy/index.html is not a redirect stub: %.300q", stub)
	}
}

func TestExport_assetPrefixOptionOverridesTheDefault(t *testing.T) {
	content := writeContent(t)
	out := filepath.Join(t.TempDir(), "dist")

	err := export.Export(context.Background(), export.Options{
		Dir:         content,
		Out:         out,
		Title:       "T",
		ThemeDir:    fixtureTheme,
		AssetPrefix: "/static/",
		Redirects:   []site.Redirect{{From: "/assets/old", To: "/guides/getting-started"}},
	})
	if err != nil {
		t.Fatalf("Export: %v", err)
	}

	if css := readAsset(t, out, filepath.Join("static", "chroma.css")); !strings.Contains(css, ".chroma") {
		t.Errorf("static/chroma.css = %.80q, want the theme stylesheet", css)
	}

	if stub := readAsset(t, out, filepath.Join("assets", "old", "index.html")); !strings.Contains(stub, `content="0; url=/guides/getting-started/"`) {
		t.Errorf("assets/old/index.html is not a redirect stub: %.300q", stub)
	}
}

func TestExport_rejectsUnsafeAssetPrefixes(t *testing.T) {
	cases := []string{"../outside/", "/../outside/", "/", "/a/../b/", "/a//b/"}

	for _, prefix := range cases {
		t.Run(prefix, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "dist")

			err := export.Export(context.Background(), export.Options{
				Dir:         writeContent(t),
				Out:         out,
				Title:       "T",
				ThemeDir:    fixtureTheme,
				AssetPrefix: prefix,
			})
			if err == nil || !strings.Contains(err.Error(), "asset prefix") {
				t.Fatalf("Export with asset prefix %q = %v, want an asset-prefix error", prefix, err)
			}

			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Errorf("failed Export left an artifact behind (stat err = %v)", statErr)
			}
		})
	}
}

// copyRedirectContent copies the redirect content fixture into a temp directory.
func copyRedirectContent(t *testing.T) string {
	t.Helper()

	content := filepath.Join(t.TempDir(), "content")

	if err := copyTree("testdata/redirect-content", content); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}

	return content
}

// writeRedirectSiteToml installs one redirect site.toml fixture in content.
func writeRedirectSiteToml(t *testing.T, content, fixture string) {
	t.Helper()

	body, err := redirectConfigFixtures.ReadFile("testdata/site-redirects/" + fixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	if err := os.WriteFile(filepath.Join(content, "site.toml"), body, 0o600); err != nil {
		t.Fatalf("write site.toml: %v", err)
	}
}

func TestExport_redirectSourcesStayOutOfTheContentPayloads(t *testing.T) {
	_, read := exportRedirectFixture(t)

	index := read("search-index.json")
	if strings.Contains(index, `"id":"/install"`) || strings.Contains(index, "legacy-install") ||
		strings.Contains(index, `"id":"/old-guides"`) || strings.Contains(index, `"url":"/old-guides/"`) ||
		strings.Contains(index, `"id":"/legacy/install"`) {
		t.Errorf("search-index.json contains a redirect source: %.400q", index)
	}

	if !strings.Contains(index, `"id":"/guides/install"`) {
		t.Errorf("search-index.json missing the target entry: %.400q", index)
	}

	graph := read("graph.json")
	if strings.Contains(graph, "legacy-install") || strings.Contains(graph, `"slug":"/install"`) ||
		strings.Contains(graph, `"slug":"/old-guides"`) || strings.Contains(graph, `"slug":"/legacy/install"`) {
		t.Errorf("graph.json contains a redirect source: %.400q", graph)
	}

	// No tag or lexicon entry was invented for a redirect.
	if lex := read("lexicon/index.html"); strings.Contains(lex, "legacy-install") || strings.Contains(lex, "old-guides") {
		t.Errorf("lexicon lists a redirect source: %.400q", lex)
	}

	// A redirect source is a URL, not a name: a wikilink to it stays a
	// missing link instead of resolving.
	home := read("index/index.html")
	if !strings.Contains(home, "wikilink--missing") || strings.Contains(home, `href="/old-guides"`) {
		t.Errorf("config redirect source resolved as a wikilink: %.400q", home)
	}
}
