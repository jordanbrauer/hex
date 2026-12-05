package provider_test

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/search"
	searchprovider "github.com/jordanbrauer/hex/search/provider"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/wiki"
	"github.com/jordanbrauer/hex/wiki/provider"
	"github.com/jordanbrauer/hex/wiki/render"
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

func boot(t *testing.T, withSearch bool, opts ...func(*provider.Provider)) (*stubWeb, *provider.Provider, *hex.App) {
	t.Helper()

	stub := &stubWeb{}
	p := &provider.Provider{Source: contentFS(t)}

	for _, fn := range opts {
		fn(p)
	}

	sources := []fs.FS{provider.Configs()}

	// App-level config (sections, site identity) layers over the
	// embedded defaults.
	appCfg, err := fs.Sub(testdataFS, "testdata/config")
	if err != nil {
		t.Fatalf("sub testdata/config: %v", err)
	}

	sources = append(sources, appCfg)

	if withSearch {
		sources = append(sources, searchprovider.Configs())
	}

	providers := []hexprovider.Service{
		&configprovider.Provider{Sources: sources},
	}

	if withSearch {
		providers = append(providers, &searchprovider.Provider{})
	}

	providers = append(providers, stub, p)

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
	_, _, kernel := boot(t, false)

	if _, err := container.Make[*wiki.Site](kernel, "wiki"); err != nil {
		t.Errorf("Make(wiki): %v", err)
	}

	if _, err := container.Make[*render.Renderer](kernel, "wiki.renderer"); err != nil {
		t.Errorf("Make(wiki.renderer): %v", err)
	}
}

func TestProvider_mountsEveryRoute(t *testing.T) {
	stub, _, _ := boot(t, false)

	cases := map[string][]string{
		"/":                       {"<title>", "Getting Started"},
		"/guides/getting-started": {"Getting Started", "On this page"},
		"/guides/":                {"Guides", "Getting Started"},
		"/tags":                   {"Tags", "setup"},
		"/lexicon":                {"All pages", "Getting Started"},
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

func TestProvider_servesSearchIndexAndHashedAssets(t *testing.T) {
	stub, _, _ := boot(t, false)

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

	// Extract the hashed asset URL from a rendered page and fetch it.
	page := get(t, stub, "/").Body.String()

	start := strings.Index(page, `href="/assets/theme.`)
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

func TestProvider_usesBoundSearchOpener(t *testing.T) {
	stub, _, kernel := boot(t, true)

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
