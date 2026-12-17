package provider_test

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/asset"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexerrors "github.com/jordanbrauer/hex/errors"
	mcpprovider "github.com/jordanbrauer/hex/mcp/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	searchprovider "github.com/jordanbrauer/hex/search/provider"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/provider"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/theme"
	"github.com/jordanbrauer/hex/web"
	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
)

//go:embed testdata
var testdataFS embed.FS

// stubWeb binds an unstarted *web.Server as "http" (web/provider would open
// a real port on Boot).
type stubWeb struct {
	hexprovider.Base

	server *web.Server
}

func (p *stubWeb) Register(app hexprovider.Application) error {
	p.server = web.New(web.Options{})

	app.Singleton("http", func(*container.Container) (any, error) {
		return p.server, nil
	})

	return nil
}

func contentFS(t *testing.T) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/content")
	if err != nil {
		t.Fatalf("sub testdata/content: %v", err)
	}

	return s
}

func boot(t *testing.T, withSearch bool, withMCP bool, opts ...func(*provider.Provider)) (*stubWeb, *provider.Provider, *hex.App) {
	t.Helper()

	return bootWith(t, withSearch, withMCP, nil, opts...)
}

// bootWith is boot plus extra providers appended after the site provider, so
// they can resolve "site.hooks" in Register and register before Boot.
func bootWith(
	t *testing.T,
	withSearch bool,
	withMCP bool,
	extra []hexprovider.Service,
	opts ...func(*provider.Provider),
) (*stubWeb, *provider.Provider, *hex.App) {
	t.Helper()

	appCfg, err := fs.Sub(testdataFS, "testdata/config")
	if err != nil {
		t.Fatalf("sub testdata/config: %v", err)
	}

	return bootWithConfig(t, appCfg, withSearch, withMCP, extra, opts...)
}

// bootWithConfig is bootWith with an explicit app-level config source, so a
// test can exercise a site.toml that differs from the shared fixture.
func bootWithConfig(
	t *testing.T,
	appCfg fs.FS,
	withSearch bool,
	withMCP bool,
	extra []hexprovider.Service,
	opts ...func(*provider.Provider),
) (*stubWeb, *provider.Provider, *hex.App) {
	t.Helper()

	fixture, err := theme.FromDirectory(os.DirFS("testdata/theme"))
	if err != nil {
		t.Fatalf("fixture theme: %v", err)
	}

	assets, err := asset.New(asset.Options{Source: asset.FromFS(fixture.Assets()), Immutable: true})
	if err != nil {
		t.Fatalf("fixture assets: %v", err)
	}

	stub := &stubWeb{}
	p := &provider.Provider{Source: contentFS(t), Theme: fixture, Assets: assets}

	for _, fn := range opts {
		fn(p)
	}

	sources := []fs.FS{provider.Configs()}

	// App-level config (sections, site identity) layers over the
	// embedded defaults.
	sources = append(sources, appCfg)

	if withSearch {
		sources = append(sources, searchprovider.Configs())
	}

	if withMCP {
		sources = append(sources, mcpprovider.Configs())
	}

	providers := []hexprovider.Service{
		&configprovider.Provider{Sources: sources},
	}

	if withSearch {
		providers = append(providers, &searchprovider.Provider{})
	}

	if withMCP {
		providers = append(providers, &mcpprovider.Provider{})
	}

	providers = append(providers, stub, p)
	providers = append(providers, extra...)

	kernel := hex.New()
	if err := kernel.Register(providers...); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	return stub, p, kernel
}

// get issues a request against the mounted echo instance.
func get(t *testing.T, stub *stubWeb, path string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	stub.server.Echo().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	return rec
}

func TestProvider_bindsSiteAndRenderer(t *testing.T) {
	_, p, kernel := boot(t, false, false)

	if _, err := container.Make[*site.Site](kernel, "site"); err != nil {
		t.Errorf("Make(site): %v", err)
	}

	// The flattened fixture config (testdata/config/site.toml) must reach
	// the site identity: a nested [site] table would leave this empty.
	if got := p.Site().Info().Title; got != "Test Docs" {
		t.Errorf("Site().Info().Title = %q, want %q (flattened site.toml)", got, "Test Docs")
	}

	if _, err := container.Make[*render.Renderer](kernel, "site.renderer"); err != nil {
		t.Errorf("Make(site.renderer): %v", err)
	}
}

func TestProvider_mountsEveryRoute(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	cases := map[string][]string{
		"/":                       {"<title>", "Getting Started"},
		"/guides/getting-started": {"Getting Started", "On this page"},
		"/guides/":                {"Guides", "Getting Started"},
		"/tags":                   {"Tags", "setup"},
		"/lexicon":                {"All pages", "Getting Started"},
		"/stats":                  {"Stats", "@org/platform", "Stale Notes", "Nowhere Land"},
		"/search?q=connection":    {"Search", "Connection Account"},
		"/nope":                   {"Not found"},
	}

	for path, wants := range cases {
		rec := get(t, stub, path)

		wantStatus := http.StatusOK
		if path == "/nope" {
			wantStatus = http.StatusNotFound
		}

		if rec.Code != wantStatus {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, wantStatus)
			continue
		}

		for _, want := range wants {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("GET %s missing %q", path, want)
			}
		}
	}
}

func TestProvider_servesTheConfiguredAPIPageAndSpec(t *testing.T) {
	appCfg, err := fs.Sub(testdataFS, "testdata/config-api")
	if err != nil {
		t.Fatalf("sub config-api: %v", err)
	}

	apiContent, err := fs.Sub(testdataFS, "testdata/api-content")
	if err != nil {
		t.Fatalf("sub api-content: %v", err)
	}

	stub, _, _ := bootWithConfig(t, appCfg, false, false, nil, func(p *provider.Provider) {
		p.Source = apiContent
	})

	page := get(t, stub, render.APISlug)
	if page.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", render.APISlug, page.Code)
	}

	for _, want := range []string{
		`data-spec-url="/api/openapi.json"`,
		`href="/assets/css/api.css"`,
		`src="/assets/js/api.js"`,
		`href="/api"`,
	} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("GET %s missing %q: %.400q", render.APISlug, want, page.Body.String())
		}
	}

	for _, unwanted := range []string{"cdn.", "unpkg.com", "jsdelivr"} {
		if strings.Contains(page.Body.String(), unwanted) {
			t.Errorf("API page relies on a CDN %q", unwanted)
		}
	}

	spec := get(t, stub, "/api/openapi.json")
	if spec.Code != http.StatusOK {
		t.Fatalf("GET /api/openapi.json = %d, want 200", spec.Code)
	}

	if !strings.Contains(spec.Body.String(), "Provider Fixture API") {
		t.Errorf("GET /api/openapi.json = %.300q, want the configured spec", spec.Body.String())
	}

	if ct := spec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("GET /api/openapi.json Content-Type = %q, want application/json", ct)
	}

	if index := get(t, stub, "/"); !strings.Contains(index.Body.String(), `href="/api"`) {
		t.Errorf("configured API tab missing from index: %.400q", index.Body.String())
	}
}

func TestProvider_hidesAPIWhenUnconfigured(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	if index := get(t, stub, "/"); strings.Contains(index.Body.String(), `href="/api"`) {
		t.Errorf("unconfigured provider rendered an API nav tab: %.400q", index.Body.String())
	}

	for _, route := range []string{render.APISlug, "/api/openapi.json"} {
		rec := get(t, stub, route)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 for an unconfigured API page", route, rec.Code)
		}

		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("GET %s Content-Type = %q, want text/html for the themed 404", route, ct)
		}
	}
}

func TestProvider_statsRouteRendersTheCompleteStats(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	rec := get(t, stub, render.StatsSlug)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", render.StatsSlug, rec.Code)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("GET %s Content-Type = %q, want text/html", render.StatsSlug, ct)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("GET %s Cache-Control = %q, want no-cache", render.StatsSlug, cc)
	}

	body := rec.Body.String()

	// Every Stats field group the provider-owned page must surface: counts,
	// freshness distribution, owners/authors, expired entries with staleness,
	// and wanted targets.
	for _, want := range []string{
		"5 entries",
		"1 verified · 1 expired · 3 unverified",
		"2 authors",
		"@org/platform",
		"@jorb",
		"Stale Notes",
		"days stale",
		"Nowhere Land",
		`class="verified"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s missing %q: %.600q", render.StatsSlug, want, body)
		}
	}
}

func TestProvider_statsRouteRendersAnEmptyCorpus(t *testing.T) {
	// No content at all: the stats page is still a page, with zeroed data.
	stub, _, _ := boot(t, false, false, func(p *provider.Provider) { p.Source = fstest.MapFS{} })

	rec := get(t, stub, render.StatsSlug)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200 for an empty corpus", render.StatsSlug, rec.Code)
	}

	body := rec.Body.String()

	for _, want := range []string{"0 entries", "0 verified", "0 expired", "0 authors"} {
		if !strings.Contains(body, want) {
			t.Errorf("empty-corpus stats page missing %q: %.400q", want, body)
		}
	}
}

func TestProvider_statsRouteWithoutTheThemePageIs404(t *testing.T) {
	// A theme that ships no stats page: the route still exists (it is the
	// provider's, not per-theme plumbing) but answers with the themed
	// not-found page rather than a render error.
	bare, err := theme.FromDirectory(os.DirFS("testdata/theme-bare"))
	if err != nil {
		t.Fatalf("bare theme: %v", err)
	}

	stub, _, _ := boot(t, false, false, func(p *provider.Provider) { p.Theme = bare })

	rec := get(t, stub, render.StatsSlug)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET %s without a stats template = %d, want 404", render.StatsSlug, rec.Code)
	}

	if body := rec.Body.String(); !strings.Contains(body, "Nothing here") {
		t.Errorf("GET %s = %.300q, want the themed not-found page", render.StatsSlug, body)
	}
}

func TestProvider_statsPageIsAGraphNodeButNotASearchDocument(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	// The search index carries content only: the stats route is a
	// maintenance report, not a searchable page.
	index := get(t, stub, "/search-index.json").Body.String()

	for _, unwanted := range []string{`"id":"/stats"`, `"url":"/stats"`, `"title":"Stats"`} {
		if strings.Contains(index, unwanted) {
			t.Errorf("search index carries the stats page (%s): %.300q", unwanted, index)
		}
	}

	// The link graph does list it, so graph consumers see every route.
	var payload struct {
		Nodes []struct {
			Slug  string `json:"slug"`
			Title string `json:"title"`
		} `json:"nodes"`
	}

	rec := get(t, stub, "/api/graph")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph = %d, want 200", rec.Code)
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("graph payload is not valid JSON: %v", err)
	}

	found := false
	for _, node := range payload.Nodes {
		if node.Slug == render.StatsSlug {
			found = true

			if node.Title != "Stats" {
				t.Errorf("stats graph node title = %q, want Stats", node.Title)
			}
		}
	}

	if !found {
		t.Errorf("GET /api/graph nodes missing %q: %+v", render.StatsSlug, payload.Nodes)
	}
}

func TestProvider_servesSearchIndexAndHashedAssets(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	rec := get(t, stub, "/search-index.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /search-index.json = %d", rec.Code)
	}

	var payload struct {
		Docs []struct {
			S string `json:"s"`
		} `json:"docs"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("search index not JSON: %v", err)
	}

	if len(payload.Docs) == 0 {
		t.Fatal("search index empty")
	}

	// Extract the hashed theme asset URL from a rendered page and fetch it
	// (chroma.css is theme-owned and always present; css/app.css/js/app.js are
	// built by pnpm and covered by the palette test).
	page := get(t, stub, "/").Body.String()

	start := strings.Index(page, `href="/assets/chroma.css"`)
	if start < 0 {
		t.Fatalf("no hashed asset URL in page: %.300q", page)
	}

	start += len(`href="`)

	end := strings.Index(page[start:], `"`)
	assetURL := page[start : start+end]

	rec = get(t, stub, assetURL)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", assetURL, rec.Code)
	}

	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset Cache-Control = %q, want immutable", cc)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("asset Content-Type = %q, want text/css", ct)
	}
}

// assetsBinder stands in for hex/web/provider: it binds a built frontend as
// the shared "assets" key without opening a listener.
type assetsBinder struct {
	hexprovider.Base

	assets *asset.Assets
}

// Register binds the set under the shared "assets" key.
func (p *assetsBinder) Register(app hexprovider.Application) error {
	app.Singleton("assets", func(*container.Container) (any, error) {
		return p.assets, nil
	})

	return nil
}

// assetsFrom builds a set over an in-memory frontend tree.
func assetsFrom(t *testing.T, files fstest.MapFS) *asset.Assets {
	t.Helper()

	set, err := asset.New(asset.Options{Source: asset.FromFS(files)})
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	return set
}

func TestProvider_resolvesTheSharedAssetsBinding(t *testing.T) {
	bound, err := asset.New(asset.Options{
		Source: asset.FromFS(fstest.MapFS{
			"css/bound.css": {Data: []byte("/* shared binding */")},
		}),
		Prefix: "/static/",
	})
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	stub, _, _ := bootWith(t, false, false, []hexprovider.Service{&assetsBinder{assets: bound}}, func(p *provider.Provider) {
		p.Assets = nil
	})

	rec := get(t, stub, "/static/css/bound.css")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET bound asset = %d, want 200", rec.Code)
	}

	if body := rec.Body.String(); !strings.Contains(body, "shared binding") {
		t.Errorf("GET bound asset = %q, want the shared set's file", body)
	}

	// The binding's prefix reaches templates through the resolved set...
	if page := get(t, stub, "/").Body.String(); !strings.Contains(page, `href="/static/chroma.css"`) {
		t.Errorf("page does not resolve asset() through the bound set (want /static/chroma.css): %.300q", page)
	}

	// ...and theme files remain the fallback layer under that same prefix.
	if body := get(t, stub, "/static/chroma.css").Body.String(); !strings.Contains(body, ".chroma") {
		t.Errorf("GET theme fallback = %.80q, want the theme stylesheet", body)
	}
}

func TestProvider_prefersExplicitAssetsOverTheBinding(t *testing.T) {
	explicit := assetsFrom(t, fstest.MapFS{
		"shared.css": {Data: []byte("/* explicit */")},
	})
	bound := assetsFrom(t, fstest.MapFS{
		"shared.css": {Data: []byte("/* binding */")},
	})

	stub, _, _ := bootWith(t, false, false, []hexprovider.Service{&assetsBinder{assets: bound}}, func(p *provider.Provider) {
		p.Assets = explicit
	})

	if body := get(t, stub, "/assets/shared.css").Body.String(); !strings.Contains(body, "explicit") {
		t.Errorf("GET shared.css = %q, want the explicit set's copy", body)
	}
}

func TestProvider_resolvedAssetSetPrefixWinsOverExplicitPrefix(t *testing.T) {
	explicit, err := asset.New(asset.Options{
		Source: asset.FromFS(fstest.MapFS{"css/app.css": {Data: []byte("/* explicit */")}}),
		Prefix: "/static/",
	})
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	stub, _, _ := boot(t, false, false, func(p *provider.Provider) {
		p.Assets = explicit
		p.AssetPrefix = "/other/"
	})

	page := get(t, stub, "/").Body.String()
	if !strings.Contains(page, `href="/static/chroma.css"`) || strings.Contains(page, `href="/other/chroma.css"`) {
		t.Errorf("page did not use the resolved set prefix over explicit prefix: %.400q", page)
	}

	if rec := get(t, stub, "/static/chroma.css"); rec.Code != http.StatusOK {
		t.Errorf("GET resolved-prefix asset = %d, want 200", rec.Code)
	}

	if rec := get(t, stub, "/other/chroma.css"); rec.Code != http.StatusNotFound {
		t.Errorf("GET explicit-prefix asset = %d, want 404", rec.Code)
	}
}

func TestProvider_explicitAssetPrefixAppliesWithoutAnAssetSet(t *testing.T) {
	th, err := theme.FromDirectory(os.DirFS("testdata/theme-no-assets"))
	if err != nil {
		t.Fatalf("no-assets theme: %v", err)
	}

	stub, _, _ := boot(t, false, false, func(p *provider.Provider) {
		p.Theme = th
		p.Assets = nil
		p.AssetPrefix = "/media/"
		p.Redirects = []site.Redirect{{From: "/assets/legacy", To: "/guides/"}}
	})

	rec := get(t, stub, "/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /nope = %d, want 404", rec.Code)
	}

	if body := rec.Body.String(); !strings.Contains(body, `href="/media/app.css"`) {
		t.Errorf("explicit prefix did not reach templates without an asset set: %.300q", body)
	}

	// Redirect validation reserves the same resolved prefix, so /assets/ is an
	// ordinary redirect route here.
	if rec := get(t, stub, "/assets/legacy"); rec.Code != http.StatusMovedPermanently {
		t.Errorf("GET /assets/legacy = %d, want 301 outside the resolved prefix", rec.Code)
	}
}

func TestProvider_servesThemeAssetsWhenNoAssetSetExists(t *testing.T) {
	// No explicit set and no "assets" binding: the theme's own files are
	// still served, so a theme-only site is not silently blank.
	stub, _, _ := boot(t, false, false, func(p *provider.Provider) { p.Assets = nil })

	rec := get(t, stub, "/assets/chroma.css")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET theme asset = %d, want 200", rec.Code)
	}

	if body := rec.Body.String(); !strings.Contains(body, ".chroma") {
		t.Errorf("GET theme asset = %.80q, want the theme stylesheet", body)
	}
}

func TestProvider_unionsThemeAssetsUnderTheProjectFrontend(t *testing.T) {
	// The project frontend overrides a same-named theme file and still
	// serves its own files; the theme remains the fallback layer.
	frontend := assetsFrom(t, fstest.MapFS{
		"chroma.css":  {Data: []byte("/* project chroma */")},
		"css/app.css": {Data: []byte("/* project app */")},
	})

	stub, _, _ := boot(t, false, false, func(p *provider.Provider) { p.Assets = frontend })

	if body := get(t, stub, "/assets/chroma.css").Body.String(); !strings.Contains(body, "project chroma") {
		t.Errorf("GET chroma.css = %q, want the project override", body)
	}

	if body := get(t, stub, "/assets/css/app.css").Body.String(); !strings.Contains(body, "project app") {
		t.Errorf("GET css/app.css = %q, want the project file", body)
	}
}

func TestProvider_withoutAnyAssetsStillServesTheTheme(t *testing.T) {
	bare, err := theme.FromDirectory(os.DirFS("testdata/theme-bare"))
	if err != nil {
		t.Fatalf("bare theme: %v", err)
	}

	stub, _, _ := boot(t, false, false, func(p *provider.Provider) {
		p.Theme = bare
		p.Assets = nil
	})

	// The provider is usable: a page renders from the theme...
	if rec := get(t, stub, "/nope"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Nothing here") {
		t.Errorf("GET /nope = %d %.80q, want the themed not-found page", rec.Code, rec.Body.String())
	}

	// ...and no /assets/ route is mounted when neither the theme nor the app
	// supplies a set.
	for _, route := range stub.server.Echo().Router().Routes() {
		if strings.HasPrefix(route.Path, "/assets/") {
			t.Errorf("route %q is mounted, want no /assets/ route without an asset set", route.Path)
		}
	}
}

// withErrorPage layers the 500 fixture theme at dir over the boot theme,
// opting the provider into themed server errors without changing
// testdata/theme (which the other tests boot as-is).
func withErrorPage(t *testing.T, dir string) func(*provider.Provider) {
	t.Helper()

	errTheme, err := theme.FromDirectory(os.DirFS(dir))
	if err != nil {
		t.Fatalf("500 fixture theme %s: %v", dir, err)
	}

	return func(p *provider.Provider) {
		p.Theme = theme.Overlay(p.Theme, errTheme)
	}
}

func TestProvider_themed500RendersForErrorsAndPanics(t *testing.T) {
	stub, _, _ := boot(t, false, false, withErrorPage(t, "testdata/theme500"))

	e := stub.server.Echo()
	e.GET("/boom", func(c *echo.Context) error { return errors.New("kaboom") })
	e.GET("/panic", func(c *echo.Context) error { panic("kaboom") })
	e.GET("/unavailable", func(c *echo.Context) error {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "down")
	})

	cases := map[string]struct {
		status int
		marker string
	}{
		"/boom":        {http.StatusInternalServerError, "status 500"},
		"/panic":       {http.StatusInternalServerError, "status 500"},
		"/unavailable": {http.StatusServiceUnavailable, "status 503"},
	}

	for path, tc := range cases {
		rec := get(t, stub, path)

		if rec.Code != tc.status {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, tc.status)

			continue
		}

		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("GET %s Content-Type = %q, want text/html", path, ct)
		}

		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("GET %s Cache-Control = %q, want no-cache", path, cc)
		}

		body := rec.Body.String()

		// Themed markers: the 500 page itself plus the shared BaseView
		// (site identity, design tokens, nav sections).
		for _, want := range []string{"Something went wrong", tc.marker, "Test Docs", ":root{", ">Guides</a>"} {
			if !strings.Contains(body, want) {
				t.Errorf("GET %s themed 500 missing %q", path, want)
			}
		}
	}
}

func TestProvider_themed500Leaves404HandlingAlone(t *testing.T) {
	stub, _, _ := boot(t, false, false, withErrorPage(t, "testdata/theme500"))

	// The catch-all keeps writing its own themed 404 page.
	rec := get(t, stub, "/nope")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /nope = %d, want 404", rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "Not found") {
		t.Errorf("GET /nope missing the themed not-found page: %.200q", body)
	}

	if strings.Contains(body, "Something went wrong") {
		t.Error("GET /nope rendered the 500 page for a 404")
	}

	// A returned 4xx HTTPError still gets the shared problem+json boundary.
	stub.server.Echo().GET("/gone", func(c *echo.Context) error {
		return echo.NewHTTPError(http.StatusNotFound, "gone")
	})

	rec = get(t, stub, "/gone")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /gone = %d, want 404", rec.Code)
	}

	if strings.Contains(rec.Body.String(), "Something went wrong") {
		t.Error("GET /gone rendered the 500 page for a 404")
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("GET /gone Content-Type = %q, want problem+json", ct)
	}

	var goneProblem web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &goneProblem); err != nil {
		t.Fatalf("decode /gone problem: %v", err)
	}

	if goneProblem.Status != http.StatusNotFound || goneProblem.Code != "not_found" || goneProblem.Kind != "not_found" || goneProblem.Detail != "gone" {
		t.Errorf("GET /gone problem = %+v", goneProblem)
	}
}

func TestProvider_themed500FallsBackWhenThePageFailsToRender(t *testing.T) {
	// A 500 page that errors at execution time (here: a missing partial) must
	// not leave a half-written response. The renderer renders to a buffer, so
	// the failure falls back to the shared hex/web problem+json boundary.
	stub, _, _ := boot(t, false, false, withErrorPage(t, "testdata/theme500-broken"))

	stub.server.Echo().GET("/boom", func(c *echo.Context) error { return errors.New("kaboom") })

	rec := get(t, stub, "/boom")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("GET /boom = %d, want 500", rec.Code)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("broken 500 page Content-Type = %q, want application/problem+json", ct)
	}

	if strings.Contains(rec.Body.String(), "{{template") || strings.Contains(rec.Body.String(), "no such template") || strings.Contains(rec.Body.String(), "kaboom") {
		t.Errorf("GET /boom leaked a template or internal error body: %.200q", rec.Body.String())
	}

	var problem web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}

	if problem.Status != http.StatusInternalServerError || problem.Code != "internal" || problem.Kind != "internal" || problem.Detail != hexerrors.DefaultInternalMessage {
		t.Errorf("GET /boom problem = %+v", problem)
	}
}

func TestProvider_fallsBackToSharedProblemHandlingWithoutA500Page(t *testing.T) {
	// The fixture theme ships no 500 template: boot still succeeds and the
	// shared hex/web error boundary renders problem+json for 5xx responses.
	stub, _, _ := boot(t, false, false)

	e := stub.server.Echo()
	e.GET("/boom", func(c *echo.Context) error { return errors.New("kaboom") })
	e.GET("/panic", func(c *echo.Context) error { panic("kaboom") })

	for _, path := range []string{"/boom", "/panic"} {
		rec := get(t, stub, path)

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("GET %s = %d, want 500", path, rec.Code)
		}

		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
			t.Errorf("GET %s Content-Type = %q, want application/problem+json", path, ct)
		}

		if strings.Contains(rec.Body.String(), "Something went wrong") {
			t.Errorf("GET %s rendered a themed 500 without a 500 template", path)
		}

		if strings.Contains(rec.Body.String(), "kaboom") {
			t.Errorf("GET %s leaked error text: %s", path, rec.Body.String())
		}

		var problem web.Problem
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
			t.Fatalf("GET %s decode problem: %v", path, err)
		}

		if problem.Status != http.StatusInternalServerError || problem.Title != "Internal Server Error" || problem.Code != "internal" || problem.Kind != "internal" || problem.Detail != hexerrors.DefaultInternalMessage {
			t.Errorf("GET %s problem = %+v", path, problem)
		}
	}
}

func TestProvider_themed500ReportsOnceThroughSharedBoundary(t *testing.T) {
	stub, _, _ := boot(t, false, false, withErrorPage(t, "testdata/theme500"))

	var (
		mu      sync.Mutex
		reports []web.ErrorReport
	)

	stub.server.SetErrorReporter(func(report web.ErrorReport) {
		mu.Lock()
		defer mu.Unlock()
		reports = append(reports, report)
	})

	e := stub.server.Echo()
	e.GET("/boom", func(c *echo.Context) error { return errors.New("kaboom") })
	e.GET("/panic", func(c *echo.Context) error { panic("secret kaboom") })
	e.GET("/gone", func(c *echo.Context) error { return echo.NewHTTPError(http.StatusNotFound, "gone") })
	e.GET("/conflict", func(c *echo.Context) error {
		return hexerrors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").With("sku", "A-1")
	})

	request := func(path, requestID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(echo.HeaderXRequestID, requestID)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		return rec
	}

	boom := request("/boom", "req-boom")
	panicRec := request("/panic", "req-panic")
	gone := request("/gone", "req-gone")
	conflict := request("/conflict", "req-conflict")

	if boom.Code != http.StatusInternalServerError || !strings.HasPrefix(boom.Header().Get("Content-Type"), "text/html") {
		t.Errorf("GET /boom = %d content-type=%q, want themed 500 HTML", boom.Code, boom.Header().Get("Content-Type"))
	}

	if panicRec.Code != http.StatusInternalServerError || !strings.HasPrefix(panicRec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("GET /panic = %d content-type=%q, want themed 500 HTML", panicRec.Code, panicRec.Header().Get("Content-Type"))
	}

	if strings.Contains(panicRec.Body.String(), "secret kaboom") {
		t.Errorf("GET /panic leaked panic text: %.200q", panicRec.Body.String())
	}

	if gone.Code != http.StatusNotFound || !strings.HasPrefix(gone.Header().Get("Content-Type"), echo.MIMEApplicationProblemJSON) {
		t.Errorf("GET /gone = %d content-type=%q, want problem+json", gone.Code, gone.Header().Get("Content-Type"))
	}

	if conflict.Code != http.StatusConflict || !strings.HasPrefix(conflict.Header().Get("Content-Type"), echo.MIMEApplicationProblemJSON) {
		t.Errorf("GET /conflict = %d content-type=%q, want problem+json", conflict.Code, conflict.Header().Get("Content-Type"))
	}

	var conflictProblem web.Problem
	if err := json.Unmarshal(conflict.Body.Bytes(), &conflictProblem); err != nil {
		t.Fatalf("decode conflict problem: %v", err)
	}

	if conflictProblem.Code != "widget.out_of_stock" || conflictProblem.Kind != "conflict" || conflictProblem.Detail != "insufficient stock for A-1" || conflictProblem.RequestID != "req-conflict" {
		t.Errorf("GET /conflict problem = %+v", conflictProblem)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(reports) != 4 {
		t.Fatalf("reporter calls = %d, want 4 (once per error)", len(reports))
	}

	byRequest := map[string]web.ErrorReport{}
	for _, report := range reports {
		byRequest[report.Context.RequestID] = report
	}

	if report := byRequest["req-boom"]; report.Problem.Status != http.StatusInternalServerError || report.Context.Recovered {
		t.Errorf("boom report = %+v", report)
	}

	if report := byRequest["req-panic"]; !report.Context.Recovered || len(report.Context.Stack) == 0 || report.Problem.Status != http.StatusInternalServerError {
		t.Errorf("panic report = %+v", report)
	}

	if report := byRequest["req-gone"]; report.Problem.Status != http.StatusNotFound || report.Problem.Code != "not_found" || report.Context.Recovered {
		t.Errorf("gone report = %+v", report)
	}

	if report := byRequest["req-conflict"]; report.Problem.Status != http.StatusConflict || report.Envelope.Code != "widget.out_of_stock" {
		t.Errorf("conflict report = %+v", report)
	}
}

func TestProvider_usesBoundSearchOpener(t *testing.T) {
	stub, _, kernel := boot(t, true, false)

	opener, err := container.Make[search.Opener](kernel, "search")
	if err != nil {
		t.Fatalf("Make(search): %v", err)
	}

	if opener == nil {
		t.Fatal("search opener not bound")
	}

	// Site search still works end to end with the provider-supplied
	// driver (sqlite FTS5 by default).
	rec := get(t, stub, "/search?q=services")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Connection Account") {
		t.Errorf("search via bound opener failed: %d %.200q", rec.Code, rec.Body.String())
	}
}

func TestProvider_requiresSource(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs()}},
		&provider.Provider{},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "Source is required") {
		t.Fatalf("Bootstrap without Source = %v, want Source-required error", err)
	}
}

func TestProvider_registersMCPToolsWhenServerPresent(t *testing.T) {
	stub, _, _ := boot(t, false, true)

	httpSrv := httptest.NewServer(stub.server.Echo())
	t.Cleanup(httpSrv.Close)

	c, err := mcpclient.NewStreamableHttpClient(httpSrv.URL + "/mcp")
	if err != nil {
		t.Fatalf("client: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "test", Version: "0"}

	if _, err := c.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	tools, err := c.ListTools(context.Background(), mcplib.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}

	for _, want := range []string{"search_wiki", "get_entry", "list_sections", "list_tags"} {
		if !names[want] {
			t.Errorf("MCP tool %q not registered (have %v)", want, names)
		}
	}

	// search_wiki must find the fixture page.
	call := mcplib.CallToolRequest{}
	call.Params.Name = "search_wiki"
	call.Params.Arguments = map[string]any{"query": "connection"}

	res, err := c.CallTool(context.Background(), call)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	text, ok := res.Content[0].(mcplib.TextContent)
	if !ok || !strings.Contains(text.Text, "Connection Account") {
		t.Errorf("search_wiki result = %+v, want Connection Account", res.Content)
	}

	// get_entry for a missing slug is a tool error, not a transport error.
	call = mcplib.CallToolRequest{}
	call.Params.Name = "get_entry"
	call.Params.Arguments = map[string]any{"slug": "/nope"}

	res, err = c.CallTool(context.Background(), call)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	if !res.IsError {
		t.Error("get_entry(/nope) = success, want a tool error")
	}
}

func TestProvider_appliesTheDocsMarkdownPipeline(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	rec := get(t, stub, "/guides/markdown-features")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET markdown-features = %d", rec.Code)
	}

	html := rec.Body.String()

	// GFM table (embedded defaults enable it).
	if !strings.Contains(html, "<table>") || !strings.Contains(html, "<th>Feature</th>") {
		t.Errorf("GFM table did not render: %.300q", html)
	}

	// Class-based chroma highlighting on the go fence.
	if !strings.Contains(html, `class="chroma"`) {
		t.Errorf("code fence not highlighted: %.300q", html)
	}
}

func TestProvider_themeServesChromaStylesheetForHighlighting(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	// The page must link the chroma stylesheet and the asset must exist
	// and contain class rules, or class-based highlighting renders plain.
	page := get(t, stub, "/guides/markdown-features").Body.String()

	start := strings.Index(page, `href="/assets/chroma.css"`)
	if start < 0 {
		t.Fatalf("page does not link the chroma stylesheet: %.300q", page)
	}

	assetURL := "/assets/chroma.css"

	rec := get(t, stub, assetURL)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", assetURL, rec.Code)
	}

	if !strings.Contains(rec.Body.String(), ".chroma .k") {
		t.Error("chroma stylesheet missing keyword class rules")
	}
}

// mutableFS is an in-memory content tree the reload tests can edit between
// builds.
type mutableFS struct {
	mu    sync.RWMutex
	files fstest.MapFS
}

// newMutableFS copies source into a mutableFS.
func newMutableFS(t *testing.T, source fs.FS) *mutableFS {
	t.Helper()

	m := &mutableFS{files: fstest.MapFS{}}

	err := fs.WalkDir(source, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		data, err := fs.ReadFile(source, p)
		if err != nil {
			return err
		}

		m.files[p] = &fstest.MapFile{Data: data, Mode: 0o644}

		return nil
	})
	if err != nil {
		t.Fatalf("copy content into mutable fs: %v", err)
	}

	return m
}

func (m *mutableFS) Open(name string) (fs.File, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.files.Open(name)
}

// Set writes body at name, as an editor save would.
func (m *mutableFS) Set(name, body string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.files[name] = &fstest.MapFile{Data: []byte(body), Mode: 0o644}
}

func TestProvider_Reload_swapsTheServedSite(t *testing.T) {
	source := newMutableFS(t, contentFS(t))

	stub, p, _ := boot(t, false, false, func(p *provider.Provider) { p.Source = source })

	if page := get(t, stub, "/entries/connection-account").Body.String(); !strings.Contains(page, "How connection accounts work") {
		t.Fatalf("entry before reload missing fixture summary: %.300q", page)
	}

	source.Set("entries/connection-account.md",
		"---\ntitle: Renamed Account\nsummary: Rewritten while serving.\ntags: [rewrite]\n---\n\n# Renamed Account\n\nFresh body after reload.\n")

	if err := p.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	page := get(t, stub, "/entries/connection-account").Body.String()
	if !strings.Contains(page, "Renamed Account") || !strings.Contains(page, "Fresh body after reload.") {
		t.Errorf("entry page did not pick up the reload: %.300q", page)
	}

	if page := get(t, stub, "/").Body.String(); !strings.Contains(page, "Renamed Account") {
		t.Errorf("index page did not pick up the reload: %.300q", page)
	}

	if body := get(t, stub, "/search-index.json").Body.String(); !strings.Contains(body, "Renamed Account") {
		t.Errorf("search index did not pick up the reload: %.300q", body)
	}

	// The swapped site is the one the provider now reports.
	if got := p.Site().Entry("/entries/connection-account"); got == nil || got.Title != "Renamed Account" {
		t.Errorf("Site() after reload = %+v, want Renamed Account", got)
	}
}

func TestProvider_Reload_keepsThePreviousSiteOnBuildFailure(t *testing.T) {
	source := newMutableFS(t, contentFS(t))

	stub, p, _ := boot(t, false, false, func(p *provider.Provider) { p.Source = source })

	before := p.Site()

	// Unterminated YAML flow sequence: the frontmatter decode fails the
	// whole build.
	source.Set("entries/connection-account.md", "---\ntitle: [unterminated\n---\n\nBody\n")

	if err := p.Reload(context.Background()); err == nil {
		t.Fatal("Reload with broken frontmatter = nil error, want a build error")
	}

	if p.Site() != before {
		t.Error("failed Reload replaced the active site")
	}

	page := get(t, stub, "/entries/connection-account").Body.String()
	if !strings.Contains(page, "Connection Account") {
		t.Errorf("failed Reload changed the served page: %.300q", page)
	}
}

func TestProvider_sectionLandingPagesFollowTheSnapshot(t *testing.T) {
	source := newMutableFS(t, contentFS(t))

	stub, p, _ := boot(t, false, false, func(p *provider.Provider) { p.Source = source })

	source.Set("entries/connection-account.md",
		"---\ntitle: Renamed Account\ntags: [rewrite]\n---\n\nBody.\n")

	if err := p.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	page := get(t, stub, "/entries/").Body.String()
	if !strings.Contains(page, "Renamed Account") || strings.Contains(page, "Connection Account") {
		t.Errorf("section landing did not follow the reload: %.300q", page)
	}
}

func TestProvider_Reload_keepsServingInFlightRequests(t *testing.T) {
	source := newMutableFS(t, contentFS(t))

	stub, p, _ := boot(t, false, false, func(p *provider.Provider) { p.Source = source })

	// Render, fulltext search, the search-index payload, and the link
	// graph: all read the snapshot, and the search paths would panic on a
	// site whose index was closed under an in-flight request.
	paths := []string{
		"/entries/connection-account",
		"/search?q=connection",
		"/search-index.json",
		"/api/graph",
		render.StatsSlug,
	}

	readers := len(paths)

	var wg sync.WaitGroup

	stop := make(chan struct{})
	fail := make(chan string, readers)

	for i := 0; i < readers; i++ {
		path := paths[i]

		wg.Add(1)

		go func() {
			defer wg.Done()

			for {
				select {
				case <-stop:
					return
				default:
				}

				if rec := get(t, stub, path); rec.Code != http.StatusOK || rec.Body.Len() == 0 {
					fail <- "GET " + path + " = " + rec.Result().Status

					return
				}
			}
		}()
	}

	for i := 0; i < 5; i++ {
		source.Set("entries/connection-account.md",
			"---\ntitle: Connection Account\n---\n\n# Connection Account\n\nRevision "+string(rune('A'+i))+" while serving.\n")

		if err := p.Reload(context.Background()); err != nil {
			t.Fatalf("Reload %d: %v", i, err)
		}
	}

	close(stop)
	wg.Wait()
	close(fail)

	for msg := range fail {
		t.Error(msg)
	}
}

func TestProvider_servesThemeTemplateScriptsWithTheSiteSnapshot(t *testing.T) {
	scripts, err := theme.FromDirectory(os.DirFS("testdata/theme-scripts"))
	if err != nil {
		t.Fatalf("script theme: %v", err)
	}

	stub, _, _ := boot(t, false, false, func(p *provider.Provider) {
		p.Theme = theme.Overlay(p.Theme, scripts)
	})

	page := get(t, stub, "/nope").Body.String()
	for _, want := range []string{"Served Not Found", "served:missing|ServedBrand|served-teal|served-fennel"} {
		if !strings.Contains(page, want) {
			t.Errorf("GET /nope missing %q: %.400q", want, page)
		}
	}
}
