package web_test

import (
	"compress/gzip"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	hexerrors "github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/web"
)

func securityRequest(srv *web.Server, method, path string, headers map[string]string, secure bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)

	if secure {
		req.TLS = &tls.ConnectionState{}
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func TestSecurityHeaders_defaultBaselineAppliesToHTTPAndHTTPS(t *testing.T) {
	srv := web.New(web.Options{DisableLogger: true, HealthPath: "-", ReadyPath: "-"})
	srv.Echo().GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
	srv.Echo().GET("/fail", func(c *echo.Context) error { return errors.New("boom") })

	plain := securityRequest(srv, http.MethodGet, "/ok", nil, false)
	if plain.Code != http.StatusOK {
		t.Fatalf("HTTP /ok status = %d", plain.Code)
	}

	if got := plain.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}

	if got := plain.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Errorf("Referrer-Policy = %q", got)
	}

	if got := plain.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}

	if got := plain.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS on plain HTTP = %q, want empty", got)
	}

	if got := plain.Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("default CSP = %q, want empty/configurable", got)
	}

	secure := securityRequest(srv, http.MethodGet, "/ok", nil, true)
	if got := secure.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("HTTPS HSTS = %q, want max-age=31536000", got)
	}

	failed := securityRequest(srv, http.MethodGet, "/fail", nil, true)
	if failed.Code != http.StatusInternalServerError {
		t.Fatalf("error status = %d, want 500", failed.Code)
	}

	if failed.Header().Get("X-Content-Type-Options") != "nosniff" || failed.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("security headers missing from error response: %v", failed.Header())
	}

	if failed.Header().Get("X-Request-Id") == "" {
		t.Error("request ID missing from error response")
	}
}

func TestSecurityHeaders_configurableTrustProxyAndDisable(t *testing.T) {
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
		SecurityHeaders: &web.SecurityHeaders{
			HSTSMaxAge:            2 * time.Hour,
			HSTSIncludeSubDomains: true,
			HSTSPreload:           true,
			TrustProxy:            true,
			ContentTypeOptions:    "nosniff",
			ReferrerPolicy:        "no-referrer",
			FrameOptions:          "SAMEORIGIN",
			ContentSecurityPolicy: "default-src 'self'",
		},
	})
	srv.Echo().GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })

	proxied := securityRequest(srv, http.MethodGet, "/ok", map[string]string{"X-Forwarded-Proto": "https"}, false)
	if got := proxied.Header().Get("Strict-Transport-Security"); got != "max-age=7200; includeSubDomains; preload" {
		t.Errorf("proxied HSTS = %q", got)
	}

	if proxied.Header().Get("Referrer-Policy") != "no-referrer" ||
		proxied.Header().Get("X-Frame-Options") != "SAMEORIGIN" ||
		proxied.Header().Get("Content-Security-Policy") != "default-src 'self'" {
		t.Errorf("custom security headers = %v", proxied.Header())
	}

	noProxyHeader := securityRequest(srv, http.MethodGet, "/ok", nil, false)
	if got := noProxyHeader.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS without TLS or forwarded https = %q, want empty", got)
	}

	untrusted := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
		SecurityHeaders:  &web.SecurityHeaders{TrustProxy: false},
	})
	untrusted.Echo().GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })

	if got := securityRequest(untrusted, http.MethodGet, "/ok", map[string]string{"X-Forwarded-Proto": "https"}, false).Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("untrusted forwarded https emitted HSTS %q", got)
	}

	omitted := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
		SecurityHeaders: &web.SecurityHeaders{
			DisableHSTS:        true,
			ContentTypeOptions: "-",
			ReferrerPolicy:     "-",
			FrameOptions:       "-",
		},
	})
	omitted.Echo().GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
	omittedRec := securityRequest(omitted, http.MethodGet, "/ok", nil, true)

	for _, header := range []string{"Strict-Transport-Security", "X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options"} {
		if got := omittedRec.Header().Get(header); got != "" {
			t.Errorf("omitted header %s = %q, want empty", header, got)
		}
	}

	disabled := web.New(web.Options{
		DisableLogger:          true,
		DisableRequestID:       true,
		HealthPath:             "-",
		ReadyPath:              "-",
		DisableSecurityHeaders: true,
	})
	disabled.Echo().GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
	disabledRec := securityRequest(disabled, http.MethodGet, "/ok", nil, true)

	if got := disabledRec.Header().Get("X-Content-Type-Options"); got != "" {
		t.Errorf("disabled security headers still set %q", got)
	}
}

func TestValidateCORSConfig_rejectsUnsafeCombinations(t *testing.T) {
	valid := []echomw.CORSConfig{
		{AllowOrigins: []string{"https://app.example"}, AllowCredentials: true},
		{AllowOrigins: []string{"*"}},
		{},
		{
			AllowCredentials: true,
			UnsafeAllowOriginFunc: func(*echo.Context, string) (string, bool, error) {
				return "https://app.example", true, nil
			},
		},
	}

	for i, cfg := range valid {
		if err := web.ValidateCORSConfig(cfg); err != nil {
			t.Errorf("valid case %d rejected: %v", i, err)
		}
	}

	invalid := []echomw.CORSConfig{
		{AllowOrigins: []string{"*"}, AllowCredentials: true},
		{AllowOrigins: []string{"*", "https://app.example"}},
		{AllowOrigins: []string{"not an origin"}},
	}

	for i, cfg := range invalid {
		err := web.ValidateCORSConfig(cfg)
		if err == nil {
			t.Errorf("invalid case %d accepted", i)
			continue
		}

		if code := hexerrors.CodeOf(err); code != "web.invalid_cors" {
			t.Errorf("invalid case %d code = %q, want web.invalid_cors", i, code)
		}
	}
}

func TestNew_panicsOnWildcardCredentialsCORS(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("web.New accepted wildcard CORS with credentials")
		}
	}()

	_ = web.New(web.Options{
		CORSConfig: &echomw.CORSConfig{AllowOrigins: []string{"*"}, AllowCredentials: true},
	})
}

func TestCORS_preflightShortCircuitsBeforeSessionAuthAndCSRF(t *testing.T) {
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
		CORSConfig: &echomw.CORSConfig{
			AllowOrigins:     []string{"https://app.example"},
			AllowCredentials: true,
			AllowMethods:     []string{http.MethodGet, http.MethodPost},
			AllowHeaders:     []string{"X-CSRF-Token"},
		},
	})

	var calls []string
	marker := func(name string) echo.MiddlewareFunc {
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				calls = append(calls, name)

				return next(c)
			}
		}
	}

	srv.Echo().Use(marker("session"), marker("auth"), marker("csrf"))
	srv.Echo().POST("/submit", func(c *echo.Context) error {
		calls = append(calls, "handler")

		return c.String(http.StatusOK, "ok")
	})

	preflight := securityRequest(srv, http.MethodOptions, "/submit", map[string]string{
		"Origin":                         "https://app.example",
		"Access-Control-Request-Method":  http.MethodPost,
		"Access-Control-Request-Headers": "X-CSRF-Token",
	}, false)

	if preflight.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", preflight.Code)
	}

	if got := preflight.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Errorf("Access-Control-Allow-Origin = %q", got)
	}

	if got := preflight.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Access-Control-Allow-Credentials = %q, want true", got)
	}

	if len(calls) != 0 {
		t.Errorf("preflight reached downstream middleware/handler: %v", calls)
	}

	// Security headers are installed before CORS, so even the short-circuit
	// preflight response carries them.
	if got := preflight.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("preflight security headers = %q, want nosniff", got)
	}

	disallowed := securityRequest(srv, http.MethodOptions, "/submit", map[string]string{
		"Origin":                        "https://evil.example",
		"Access-Control-Request-Method": http.MethodPost,
	}, false)

	if disallowed.Code != http.StatusNoContent || disallowed.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("disallowed preflight = %d %q, want 204 with no allow-origin", disallowed.Code, disallowed.Header().Get("Access-Control-Allow-Origin"))
	}

	if len(calls) != 0 {
		t.Errorf("disallowed preflight reached downstream middleware/handler: %v", calls)
	}

	actual := securityRequest(srv, http.MethodPost, "/submit", map[string]string{"Origin": "https://app.example"}, false)
	if actual.Code != http.StatusOK {
		t.Fatalf("actual POST status = %d, want 200", actual.Code)
	}

	if got := actual.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Errorf("actual Access-Control-Allow-Origin = %q", got)
	}

	if got := actual.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("actual Access-Control-Allow-Credentials = %q", got)
	}

	wantOrder := "session,auth,csrf,handler"
	if got := strings.Join(calls, ","); got != wantOrder {
		t.Errorf("middleware order = %q, want %q", got, wantOrder)
	}
}

func TestMiddleware_panicRecoveryKeepsSecurityHeadersRequestIDAndCleanError(t *testing.T) {
	srv := web.New(web.Options{
		Compression: true,
		HealthPath:  "-",
		ReadyPath:   "-",
		CORSConfig:  &echomw.CORSConfig{AllowOrigins: []string{"https://app.example"}},
	})
	srv.Echo().GET("/panic", func(*echo.Context) error {
		panic("boom")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Origin", "https://app.example")
	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500", rec.Code)
	}

	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("security headers missing on panic response: %v", rec.Header())
	}

	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("request ID missing on panic response")
	}

	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("panic error response Content-Encoding = %q, want uncompressed problem", enc)
	}

	body := rec.Body.Bytes()
	if strings.HasPrefix(string(body), "\x1f\x8b") {
		t.Error("panic error response was gzip-compressed")
	}

	var problem web.Problem
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("decode panic problem: %v\n%s", err, body)
	}

	if problem.Status != http.StatusInternalServerError || problem.Code != hexerrors.CodeInternal {
		t.Errorf("panic problem = %+v", problem)
	}

	// Sanity check: gzip is still working on successful responses in the same
	// stack, proving the recovery reorder did not break compression.
	srv.Echo().GET("/big", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"data": strings.Repeat("hex-framework-", 100)})
	})
	req = httptest.NewRequest(http.MethodGet, "/big", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec = httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("successful response Content-Encoding = %q, want gzip", rec.Header().Get("Content-Encoding"))
	}

	reader, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}

	data, _ := io.ReadAll(reader)
	if !strings.Contains(string(data), "hex-framework-") {
		t.Errorf("gzip body = %.40q", data)
	}
}
