package provider_test

import (
	"crypto/tls"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/asset"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	hexerrors "github.com/jordanbrauer/hex/errors"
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

func TestProvider_appliesErrorBoundaryMappingAndHooks(t *testing.T) {
	var reports []web.ErrorReport

	p := &provider.Provider{
		ExtraOptions: web.Options{
			ErrorMapping: map[hexerrors.Code]web.ErrorMapping{
				"widget.extra": {Status: http.StatusTeapot, Title: "Extra Teapot"},
			},
		},
		ErrorMapping: map[hexerrors.Code]web.ErrorMapping{
			"widget.out_of_stock": {Status: http.StatusGone, Title: "Out of Stock"},
		},
		ErrorReporter: func(report web.ErrorReport) {
			reports = append(reports, report)
		},
		ErrorRenderer: func(c *echo.Context, problem web.Problem, report web.ErrorReport) bool {
			if problem.Status != http.StatusTeapot {
				return false
			}

			c.Response().Header().Set(echo.HeaderContentType, "text/plain")
			_ = c.String(problem.Status, "rendered:"+string(report.Envelope.Code))

			return true
		},
		Configure: func(srv *web.Server) error {
			srv.Echo().GET("/stock", func(*echo.Context) error {
				return hexerrors.Conflict("widget.out_of_stock", "insufficient stock")
			})
			srv.Echo().GET("/extra", func(*echo.Context) error {
				return hexerrors.Conflict("widget.extra", "extra mapping")
			})

			return nil
		},
	}

	srv := httpServer(t, register(t, p))

	request := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(echo.HeaderXRequestID, "provider-req-"+strings.TrimPrefix(path, "/"))
		rec := httptest.NewRecorder()
		srv.Echo().ServeHTTP(rec, req)

		return rec
	}

	stock := request("/stock")
	if stock.Code != http.StatusGone {
		t.Fatalf("GET /stock = %d, want mapped 410", stock.Code)
	}

	if ct := stock.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("GET /stock Content-Type = %q, want problem+json", ct)
	}

	var stockProblem web.Problem
	if err := json.Unmarshal(stock.Body.Bytes(), &stockProblem); err != nil {
		t.Fatalf("decode /stock problem: %v", err)
	}

	if stockProblem.Title != "Out of Stock" || stockProblem.Code != "widget.out_of_stock" || stockProblem.RequestID != "provider-req-stock" {
		t.Errorf("GET /stock problem = %+v", stockProblem)
	}

	extra := request("/extra")
	if extra.Code != http.StatusTeapot {
		t.Fatalf("GET /extra = %d, want mapped 418", extra.Code)
	}

	if ct := extra.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("GET /extra Content-Type = %q, want text/plain renderer override", ct)
	}

	if extra.Body.String() != "rendered:widget.extra" {
		t.Errorf("GET /extra body = %q, want renderer output", extra.Body.String())
	}

	if len(reports) != 2 {
		t.Fatalf("reporter calls = %d, want 2", len(reports))
	}

	if reports[0].Problem.Status != http.StatusGone || reports[0].Context.RequestID != "provider-req-stock" {
		t.Errorf("stock report = %+v", reports[0])
	}

	if reports[1].Problem.Status != http.StatusTeapot || reports[1].Context.RequestID != "provider-req-extra" {
		t.Errorf("extra report = %+v", reports[1])
	}
}

func securityConfigFS(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/security")
	if err != nil {
		t.Fatalf("sub testdata/security: %v", err)
	}

	return sub
}

func TestProvider_securityHeadersDefaultsAndConfigFixture(t *testing.T) {
	kernel := register(t, &provider.Provider{})
	srv := httpServer(t, kernel)

	plain := serve(t, srv, http.MethodGet, "/healthz")
	if plain.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d", plain.Code)
	}

	if plain.Header().Get("X-Content-Type-Options") != "nosniff" ||
		plain.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" ||
		plain.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("default security headers = %v", plain.Header())
	}

	if got := plain.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("plain HTTP HSTS = %q, want empty", got)
	}

	secureReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	secureReq.TLS = &tls.ConnectionState{}
	secureRec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(secureRec, secureReq)

	if got := secureRec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("HTTPS HSTS = %q", got)
	}

	custom := hex.New()
	cfg := &configprovider.Provider{
		Sources: []fs.FS{provider.Configs(), securityConfigFS(t)},
	}
	if err := cfg.Register(custom); err != nil {
		t.Fatalf("register config: %v", err)
	}

	if err := (&provider.Provider{}).Register(custom); err != nil {
		t.Fatalf("register web provider: %v", err)
	}

	customSrv := httpServer(t, custom)
	proxiedReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	proxiedReq.Header.Set("X-Forwarded-Proto", "https")
	proxiedRec := httptest.NewRecorder()
	customSrv.Echo().ServeHTTP(proxiedRec, proxiedReq)

	if got := proxiedRec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("configured hsts=false still emitted %q", got)
	}

	if proxiedRec.Header().Get("Referrer-Policy") != "no-referrer" ||
		proxiedRec.Header().Get("X-Frame-Options") != "SAMEORIGIN" ||
		proxiedRec.Header().Get("Content-Security-Policy") != "default-src 'none'" {
		t.Errorf("configured security headers = %v", proxiedRec.Header())
	}
}

func TestProvider_securityHeadersExtraOptionsOverride(t *testing.T) {
	kernel := register(t, &provider.Provider{
		ExtraOptions: web.Options{
			SecurityHeaders: &web.SecurityHeaders{
				ContentSecurityPolicy: "default-src 'self'",
				FrameOptions:          "-",
			},
		},
	})

	rec := serve(t, httpServer(t, kernel), http.MethodGet, "/healthz")
	if rec.Header().Get("Content-Security-Policy") != "default-src 'self'" {
		t.Errorf("CSP = %q", rec.Header().Get("Content-Security-Policy"))
	}

	if got := rec.Header().Get("X-Frame-Options"); got != "" {
		t.Errorf("X-Frame-Options = %q, want omitted", got)
	}

	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("baseline nosniff missing: %v", rec.Header())
	}
}

func TestProvider_rejectsUnsafeCORSConfigAndAllowsExplicitCredentials(t *testing.T) {
	kernel := newKernel(t)

	p := &provider.Provider{
		ExtraOptions: web.Options{
			CORSConfig: &middleware.CORSConfig{
				AllowOrigins:     []string{"*"},
				AllowCredentials: true,
			},
		},
	}

	err := p.Register(kernel)
	if err == nil {
		t.Fatal("Register accepted wildcard CORS with credentials")
	}

	if code := hexerrors.CodeOf(err); code != "web.invalid_cors" {
		t.Errorf("Register error code = %q, want web.invalid_cors: %v", code, err)
	}

	kernel = register(t, &provider.Provider{
		ExtraOptions: web.Options{
			CORSConfig: &middleware.CORSConfig{
				AllowOrigins:     []string{"https://app.example"},
				AllowCredentials: true,
				AllowMethods:     []string{http.MethodPost},
				AllowHeaders:     []string{"X-CSRF-Token"},
			},
		},
	})
	srv := httpServer(t, kernel)

	req := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	req.Header.Set("Origin", "https://app.example")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "X-CSRF-Token")
	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rec.Code)
	}

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Errorf("Access-Control-Allow-Origin = %q", got)
	}

	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Access-Control-Allow-Credentials = %q", got)
	}
}
