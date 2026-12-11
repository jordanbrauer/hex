package provider_test

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/asset"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexprovider "github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/provider"
)

//go:embed testdata
var testdataFS embed.FS

func distFS(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/dist")
	if err != nil {
		t.Fatalf("sub testdata/dist: %v", err)
	}

	return sub
}

func fixtureCSS(t *testing.T) string {
	t.Helper()

	data, err := fs.ReadFile(distFS(t), "assets/app.css")
	if err != nil {
		t.Fatalf("read fixture css: %v", err)
	}

	return string(data)
}

func newAssets(t *testing.T, opts asset.Options) *asset.Assets {
	t.Helper()

	if opts.Source == nil {
		opts.Source = asset.FromFS(distFS(t))
	}

	assets, err := asset.New(opts)
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	return assets
}

// newKernel returns a kernel with the config provider registered, which is
// all web/provider needs before its own Register can run.
func newKernel(t *testing.T) *hex.App {
	t.Helper()

	kernel := hex.New()

	cfg := &configprovider.Provider{Sources: []fs.FS{provider.Configs()}}
	if err := cfg.Register(kernel); err != nil {
		t.Fatalf("register config: %v", err)
	}

	return kernel
}

func register(t *testing.T, p *provider.Provider) *hex.App {
	t.Helper()

	kernel := newKernel(t)

	if err := p.Register(kernel); err != nil {
		t.Fatalf("register web provider: %v", err)
	}

	return kernel
}

func httpServer(t *testing.T, kernel *hex.App) *web.Server {
	t.Helper()

	srv, err := container.Make[*web.Server](kernel, "http")
	if err != nil {
		t.Fatalf("Make(http): %v", err)
	}

	return srv
}

func serve(t *testing.T, srv *web.Server, method, path string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, httptest.NewRequest(method, path, nil))

	return rec
}

func TestProvider_mountsAssetsAtTheirPrefixAndBindsThem(t *testing.T) {
	assets := newAssets(t, asset.Options{Prefix: "/bundle/", Immutable: true})

	kernel := register(t, &provider.Provider{Assets: assets})
	srv := httpServer(t, kernel)

	bound, err := container.Make[*asset.Assets](kernel, "assets")
	if err != nil {
		t.Fatalf("Make(assets): %v", err)
	}

	if bound != assets {
		t.Errorf("assets binding = %p, want the configured set %p", bound, assets)
	}

	rec := serve(t, srv, http.MethodGet, "/bundle/assets/app.css")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /bundle/assets/app.css = %d, want 200", rec.Code)
	}

	if body := rec.Body.String(); body != fixtureCSS(t) {
		t.Errorf("body = %q, want the fixture css", body)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q, want immutable", cc)
	}

	if rec := serve(t, srv, http.MethodHead, "/bundle/assets/app.css"); rec.Code != http.StatusOK {
		t.Errorf("HEAD /bundle/assets/app.css = %d, want 200", rec.Code)
	}

	// The mount follows the asset set's prefix, not a hard-coded /assets/.
	if rec := serve(t, srv, http.MethodGet, "/assets/assets/app.css"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /assets/assets/app.css = %d, want 404 outside the configured prefix", rec.Code)
	}

	if rec := serve(t, srv, http.MethodGet, "/bundle/missing.css"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /bundle/missing.css = %d, want 404", rec.Code)
	}
}

func TestProvider_buildsAssetsFromAssetsFrom(t *testing.T) {
	kernel := newKernel(t)

	// A stand-in for a configured disk: the factory resolves it from the
	// container during Register, exactly as generated wiring should.
	kernel.Singleton("disk.web", func(*container.Container) (any, error) {
		return asset.FromFS(distFS(t)), nil
	})

	p := &provider.Provider{
		AssetsFrom: func(app hexprovider.Application) (*asset.Assets, error) {
			src, err := container.Make[asset.Source](app, "disk.web")
			if err != nil {
				return nil, err
			}

			return asset.New(asset.Options{Source: src})
		},
	}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("register web provider: %v", err)
	}

	srv := httpServer(t, kernel)

	if rec := serve(t, srv, http.MethodGet, "/assets/assets/app.css"); rec.Code != http.StatusOK {
		t.Fatalf("GET /assets/assets/app.css = %d, want 200", rec.Code)
	}

	bound, err := container.Make[*asset.Assets](kernel, "assets")
	if err != nil {
		t.Fatalf("Make(assets): %v", err)
	}

	if got, want := bound.URL("assets/app.css"), "/assets/assets/app.css"; got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
}

func TestProvider_explicitAssetsWinOverAssetsFrom(t *testing.T) {
	assets := newAssets(t, asset.Options{Prefix: "/bundle/"})

	called := false

	kernel := register(t, &provider.Provider{
		Assets: assets,
		AssetsFrom: func(hexprovider.Application) (*asset.Assets, error) {
			called = true

			return nil, errors.New("AssetsFrom must not run when Assets is set")
		},
	})

	if called {
		t.Error("AssetsFrom ran despite an explicit Assets set")
	}

	srv := httpServer(t, kernel)

	if rec := serve(t, srv, http.MethodGet, "/bundle/assets/app.css"); rec.Code != http.StatusOK {
		t.Errorf("GET /bundle/assets/app.css = %d, want 200 from the explicit set", rec.Code)
	}
}

func TestProvider_assetsFromMayConfigureNoAssets(t *testing.T) {
	kernel := newKernel(t)

	p := &provider.Provider{
		AssetsFrom: func(hexprovider.Application) (*asset.Assets, error) {
			return nil, nil
		},
	}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("register web provider: %v", err)
	}

	if kernel.Container().Has("assets") {
		t.Error(`"assets" bound when AssetsFrom returned no set`)
	}

	if rec := serve(t, httpServer(t, kernel), http.MethodGet, "/assets/assets/app.css"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /assets/assets/app.css = %d, want 404", rec.Code)
	}
}

func TestProvider_assetConstructionErrorsAbortRegister(t *testing.T) {
	kernel := newKernel(t)

	err := (&provider.Provider{
		AssetsFrom: func(hexprovider.Application) (*asset.Assets, error) {
			return nil, errors.New("disk web is not configured")
		},
	}).Register(kernel)

	if err == nil {
		t.Fatal("Register succeeded, want the asset construction error")
	}

	for _, want := range []string{"web/provider: build assets", "disk web is not configured"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
}

func TestProvider_withoutAssetsLeavesPublicServingToStatic(t *testing.T) {
	kernel := register(t, &provider.Provider{})
	srv := httpServer(t, kernel)

	if kernel.Container().Has("assets") {
		t.Error(`"assets" bound without a configured asset set`)
	}

	// Nothing is mounted at an asset prefix when no set is configured.
	if rec := serve(t, srv, http.MethodGet, "/assets/assets/app.css"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /assets/assets/app.css = %d, want 404", rec.Code)
	}

	// web.Static keeps the hand-authored public files and SPA fallback.
	err := srv.Static(web.StaticOptions{FS: distFS(t), Prefix: "/", SPAFallback: "index.html"})
	if err != nil {
		t.Fatalf("Static: %v", err)
	}

	if rec := serve(t, srv, http.MethodGet, "/assets/app.css"); rec.Code != http.StatusOK {
		t.Errorf("GET /assets/app.css via Static = %d, want 200", rec.Code)
	}

	rec := serve(t, srv, http.MethodGet, "/some/app/route")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /some/app/route = %d, want the SPA fallback", rec.Code)
	}

	if body := rec.Body.String(); !strings.Contains(body, "single-page fallback") {
		t.Errorf("SPA fallback body = %q, want the index fixture", body)
	}
}
