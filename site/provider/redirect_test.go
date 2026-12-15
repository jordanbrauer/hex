package provider_test

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/asset"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/provider"
	"github.com/jordanbrauer/hex/site/theme"
)

// redirectContentFS is the fixture tree whose entry declares redirect_from
// routes.
func redirectContentFS(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/redirect-content")
	if err != nil {
		t.Fatalf("sub testdata/redirect-content: %v", err)
	}

	return sub
}

// redirectConfigFS is the site config fixture declaring [[redirects]].
func redirectConfigFS(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/redirect-config")
	if err != nil {
		t.Fatalf("sub testdata/redirect-config: %v", err)
	}

	return sub
}

func TestProvider_servesPermanentRedirectsForRetiredRoutes(t *testing.T) {
	stub, p, _ := boot(t, false, false, func(prov *provider.Provider) {
		prov.Source = redirectContentFS(t)
	})

	if got := len(p.Site().Redirects()); got != 2 {
		t.Fatalf("Site().Redirects() = %d, want 2", got)
	}

	cases := []string{"/install", "/install/", "/guides/legacy-install"}

	for _, path := range cases {
		rec := get(t, stub, path)

		if rec.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s = %d, want 301", path, rec.Code)
			continue
		}

		if loc := rec.Header().Get("Location"); loc != "/guides/install" {
			t.Errorf("GET %s Location = %q, want /guides/install", path, loc)
		}
	}
}

func TestProvider_redirectPreservesTheQueryString(t *testing.T) {
	stub, _, _ := boot(t, false, false, func(prov *provider.Provider) {
		prov.Source = redirectContentFS(t)
	})

	rec := get(t, stub, "/install?from=old&step=2")
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("GET /install?from=old = %d, want 301", rec.Code)
	}

	if loc := rec.Header().Get("Location"); loc != "/guides/install?from=old&step=2" {
		t.Errorf("Location = %q, want the query string preserved", loc)
	}
}

func TestProvider_servesSiteTomlRedirectDeclarations(t *testing.T) {
	stub, p, _ := bootWithConfig(t, redirectConfigFS(t), false, false, nil, func(prov *provider.Provider) {
		prov.Source = redirectContentFS(t)
	})

	if got := len(p.Site().Redirects()); got != 4 {
		t.Fatalf("Site().Redirects() = %d, want 4 (frontmatter + site.toml)", got)
	}

	if got := p.Site().Stats().Entries; got != 2 {
		t.Errorf("Stats().Entries = %d, want 2 content entries (redirects excluded)", got)
	}

	cases := map[string]string{
		"/old-guides":     "/guides/",
		"/old-guides/":    "/guides/",
		"/legacy/install": "/guides/install",
		"/install":        "/guides/install",
	}

	for path, want := range cases {
		rec := get(t, stub, path)

		if rec.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s = %d, want 301", path, rec.Code)
			continue
		}

		if loc := rec.Header().Get("Location"); loc != want {
			t.Errorf("GET %s Location = %q, want %q", path, loc, want)
		}
	}
}

func TestProvider_servesProgrammaticRedirectsToSectionLandings(t *testing.T) {
	stub, _, _ := boot(t, false, false, func(prov *provider.Provider) {
		prov.Source = redirectContentFS(t)
		prov.Redirects = []site.Redirect{{From: "/old-guides/", To: "/guides/"}}
	})

	rec := get(t, stub, "/old-guides")
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("GET /old-guides = %d, want 301", rec.Code)
	}

	if loc := rec.Header().Get("Location"); loc != "/guides/" {
		t.Errorf("GET /old-guides Location = %q, want /guides/", loc)
	}
}

func TestProvider_redirectsDoNotShadowPagesSectionsOrReservedRoutes(t *testing.T) {
	stub, _, _ := boot(t, false, false, func(prov *provider.Provider) {
		prov.Source = redirectContentFS(t)
	})

	cases := map[string]int{
		"/":                       http.StatusOK,
		"/guides/install":         http.StatusOK,
		"/guides/getting-started": http.StatusOK,
		"/guides/":                http.StatusOK,
		"/search":                 http.StatusOK,
		"/tags":                   http.StatusOK,
		"/lexicon":                http.StatusOK,
		"/stats":                  http.StatusOK,
		"/nope":                   http.StatusNotFound,
	}

	for path, want := range cases {
		rec := get(t, stub, path)

		if rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}

		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("GET %s unexpectedly redirected to %q", path, loc)
		}
	}
}

func TestProvider_redirectValidationUsesTheResolvedAssetPrefix(t *testing.T) {
	assets, err := asset.New(asset.Options{
		Source: asset.FromFS(fstest.MapFS{
			"css/app.css": {Data: []byte("/* custom prefix */")},
		}),
		Prefix: "/static/",
	})
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	stub, p, _ := boot(t, false, false, func(prov *provider.Provider) {
		prov.Source = redirectContentFS(t)
		prov.Assets = assets
		prov.Redirects = []site.Redirect{{From: "/assets/legacy", To: "/guides/"}}
	})

	if got := len(p.Site().Redirects()); got != 3 {
		t.Fatalf("Site().Redirects() = %d, want 3", got)
	}

	// /assets/ is outside the resolved asset prefix, so it is an ordinary
	// redirect route the catch-all answers.
	rec := get(t, stub, "/assets/legacy")
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("GET /assets/legacy = %d, want 301", rec.Code)
	}

	if loc := rec.Header().Get("Location"); loc != "/guides/" {
		t.Errorf("GET /assets/legacy Location = %q, want /guides/", loc)
	}

	// The theme fallback is served under the resolved prefix too.
	if rec := get(t, stub, "/static/chroma.css"); rec.Code != http.StatusOK {
		t.Errorf("GET /static/chroma.css = %d, want 200", rec.Code)
	}

	if rec := get(t, stub, "/assets/chroma.css"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /assets/chroma.css = %d, want 404 under the custom prefix", rec.Code)
	}
}

func TestProvider_rejectsARedirectUnderTheResolvedAssetPrefix(t *testing.T) {
	fixture, err := theme.FromDirectory(os.DirFS("testdata/theme"))
	if err != nil {
		t.Fatalf("fixture theme: %v", err)
	}

	assets, err := asset.New(asset.Options{
		Source: asset.FromFS(fstest.MapFS{
			"css/app.css": {Data: []byte("/* custom prefix */")},
		}),
		Prefix: "/static/",
	})
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	stub := &stubWeb{}
	p := &provider.Provider{
		Source:    redirectContentFS(t),
		Theme:     fixture,
		Assets:    assets,
		Redirects: []site.Redirect{{From: "/static/legacy", To: "/guides/"}},
	}

	kernel := hex.New()

	err = kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs(), redirectConfigFS(t)}},
		stub, p,
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	err = kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "collides with the asset tree") {
		t.Fatalf("Bootstrap with a redirect under the asset prefix = %v, want an asset-tree collision", err)
	}
}

func TestProvider_redirectSourceIsNotIndexedAsContent(t *testing.T) {
	stub, _, _ := boot(t, false, false, func(prov *provider.Provider) {
		prov.Source = redirectContentFS(t)
	})

	rec := get(t, stub, "/search-index.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /search-index.json = %d, want 200", rec.Code)
	}

	body := rec.Body.String()

	if strings.Contains(body, `"id":"/install"`) || strings.Contains(body, "legacy-install") {
		t.Errorf("search index contains a redirect source: %s", body)
	}

	if !strings.Contains(body, `"id":"/guides/install"`) {
		t.Errorf("search index missing the target entry: %s", body)
	}

	rec = get(t, stub, "/api/graph")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph = %d, want 200", rec.Code)
	}

	if graph := rec.Body.String(); strings.Contains(graph, "legacy-install") || strings.Contains(graph, `"slug":"/install"`) {
		t.Errorf("graph contains a redirect source: %s", graph)
	}
}
