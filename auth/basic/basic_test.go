package basic_test

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/basic"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/web"
)

type testUser struct {
	ID    string
	Email string
}

type fakeProvider struct {
	calls int
	fail  error
}

func (p *fakeProvider) Authenticate(_ context.Context, identifier, password string) (*testUser, auth.Principal, error) {
	p.calls++

	if p.fail != nil {
		return nil, auth.Principal{}, p.fail
	}

	if identifier == "alice@example.com" && password == "secret" {
		user := &testUser{ID: "u-1", Email: identifier}

		return user, auth.NewUserPrincipal(user.ID, []string{"editor"}, map[string]any{"email": identifier}), nil
	}

	return nil, auth.Principal{}, auth.ErrInvalidCredentials
}

func (p *fakeProvider) SetPasswordHash(context.Context, string, string) error { return nil }

var _ auth.PasswordProvider[testUser] = (*fakeProvider)(nil)

func basicHeader(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}

func request(method, path string, header string, secure bool) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}

	if secure {
		req.TLS = &tls.ConnectionState{}
	}

	return req
}

func problem(t *testing.T, rec *httptest.ResponseRecorder) web.Problem {
	t.Helper()

	var p web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem: %v\n%s", err, rec.Body.String())
	}

	return p
}

func newServer(t *testing.T, guard *basic.Guard[testUser], middleware echo.MiddlewareFunc, handler echo.HandlerFunc) *web.Server {
	t.Helper()

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().Use(middleware)
	srv.Echo().GET("/me", handler)

	return srv
}

func TestGuard_validCredentialsOverTLSSetPrincipalUserAndNoCookies(t *testing.T) {
	provider := &fakeProvider{}
	guard, err := basic.New(basic.Options[testUser]{Provider: provider})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if guard.Realm() != basic.DefaultRealm {
		t.Errorf("Realm = %q, want %q", guard.Realm(), basic.DefaultRealm)
	}

	srv := newServer(t, guard, guard.Require(), func(c *echo.Context) error {
		ctx := c.Request().Context()

		principal, ok := auth.PrincipalFrom(ctx)
		if !ok || !principal.IsUser() || principal.ID != "u-1" {
			return fmt.Errorf("principal missing from context")
		}

		user, ok := auth.User[testUser](ctx)
		if !ok || user.ID != "u-1" || user.Email != "alice@example.com" {
			return fmt.Errorf("typed user missing from context")
		}

		if got := log.PrincipalFromContext(ctx); got != "u-1" {
			return fmt.Errorf("log principal correlation = %q, want u-1", got)
		}

		return c.String(http.StatusOK, principal.ID)
	})

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", basicHeader("alice@example.com", "secret"), true))

	if rec.Code != http.StatusOK || rec.Body.String() != "u-1" {
		t.Fatalf("GET /me = %d %q", rec.Code, rec.Body.String())
	}

	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Errorf("basic auth set cookies: %v", cookies)
	}

	if rec.Header().Get(basic.HeaderName) != "" {
		t.Errorf("success response set challenge header: %q", rec.Header().Get(basic.HeaderName))
	}

	if provider.calls != 1 {
		t.Errorf("provider calls = %d, want 1", provider.calls)
	}
}

func TestGuard_rejectsMissingMalformedAndInvalidCredentialsWithChallenge(t *testing.T) {
	provider := &fakeProvider{}
	guard, err := basic.New(basic.Options[testUser]{Provider: provider, Realm: "Admin"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, guard, guard.Require(), func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	badB64 := base64.StdEncoding.EncodeToString([]byte("alice@example.com"))
	cases := map[string]string{
		"missing":         "",
		"wrong scheme":    "Bearer token",
		"bad base64":      "Basic ***",
		"missing colon":   "Basic " + badB64,
		"empty username":  "Basic " + base64.StdEncoding.EncodeToString([]byte(":secret")),
		"wrong password":  basicHeader("alice@example.com", "wrong-password"),
		"unknown account": basicHeader("nobody@example.com", "secret"),
	}

	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", header, true))

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (%s)", rec.Code, rec.Body.String())
			}

			if got := rec.Header().Get(basic.HeaderName); got != `Basic realm="Admin"` {
				t.Errorf("WWW-Authenticate = %q, want Basic realm=\\\"Admin\\\"", got)
			}

			p := problem(t, rec)
			if p.Code != errors.CodeUnauthorized || p.Kind != errors.KindUnauthorized {
				t.Errorf("problem code/kind = %q/%q, want unauthorized", p.Code, p.Kind)
			}

			if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "wrong-password") {
				t.Errorf("response leaked credentials: %s", rec.Body.String())
			}

			if len(rec.Result().Cookies()) != 0 {
				t.Errorf("401 set cookies: %v", rec.Result().Cookies())
			}
		})
	}
}

func TestGuard_requiresTLSByDefaultAndWarnsForPlainHTTP(t *testing.T) {
	provider := &fakeProvider{}
	guard, err := basic.New(basic.Options[testUser]{Provider: provider})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, guard, guard.Require(), func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", basicHeader("alice@example.com", "secret"), false))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("plain HTTP status = %d, want 401", rec.Code)
	}

	if got := rec.Header().Get(basic.HeaderName); got != `Basic realm="Restricted"` {
		t.Errorf("plain HTTP WWW-Authenticate = %q", got)
	}

	if provider.calls != 0 {
		t.Errorf("provider was called over plain HTTP: calls=%d", provider.calls)
	}

	allow, err := basic.New(basic.Options[testUser]{Provider: provider, AllowPlainHTTP: true})
	if err != nil {
		t.Fatalf("New(AllowPlainHTTP): %v", err)
	}

	plainSrv := newServer(t, allow, allow.Require(), func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	rec = httptest.NewRecorder()
	plainSrv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", basicHeader("alice@example.com", "secret"), false))

	if rec.Code != http.StatusOK {
		t.Fatalf("AllowPlainHTTP status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
}

func TestGuard_supportsTrustedProxyTLSDetection(t *testing.T) {
	provider := &fakeProvider{}
	guard, err := basic.New(basic.Options[testUser]{
		Provider: provider,
		IsTLS: func(req *http.Request) bool {
			return req.Header.Get("X-Forwarded-Proto") == "https"
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, guard, guard.Require(), func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", basicHeader("alice@example.com", "secret"))
	req.Header.Set("X-Forwarded-Proto", "https")

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("trusted proxy TLS status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
}

func TestGuard_optionalAllowsAnonymousAndRejectsBadHeader(t *testing.T) {
	provider := &fakeProvider{}
	guard, err := basic.New(basic.Options[testUser]{Provider: provider})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, guard, guard.Optional(), func(c *echo.Context) error {
		principal, ok := auth.PrincipalFrom(c.Request().Context())
		if !ok {
			return fmt.Errorf("principal missing")
		}

		if !principal.IsAuthenticated() {
			return c.String(http.StatusOK, "anonymous")
		}

		return c.String(http.StatusOK, principal.ID)
	})

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", "", true))

	if rec.Code != http.StatusOK || rec.Body.String() != "anonymous" {
		t.Fatalf("optional anonymous = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", basicHeader("alice@example.com", "secret"), true))

	if rec.Code != http.StatusOK || rec.Body.String() != "u-1" {
		t.Fatalf("optional authenticated = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", basicHeader("alice@example.com", "wrong"), true))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("optional invalid header status = %d, want 401", rec.Code)
	}
}

func TestNew_validatesProviderAndRealm(t *testing.T) {
	if _, err := basic.New(basic.Options[testUser]{}); !errors.Is(err, basic.ErrInvalidConfig) {
		t.Errorf("New(nil provider) = %v, want ErrInvalidConfig", err)
	}

	for _, realm := range []string{`bad"realm`, `bad\realm`, "bad\r\nrealm", " leading", "trailing "} {
		if _, err := basic.New(basic.Options[testUser]{Provider: &fakeProvider{}, Realm: realm}); !errors.Is(err, basic.ErrInvalidConfig) {
			t.Errorf("New(realm %q) = %v, want ErrInvalidConfig", realm, err)
		}
	}
}

func TestGuard_propagatesInternalProviderErrorsWithoutChallenge(t *testing.T) {
	provider := &fakeProvider{fail: errors.Unavailable("store.down", "store unavailable")}
	guard, err := basic.New(basic.Options[testUser]{Provider: provider})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, guard, guard.Require(), func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, request(http.MethodGet, "/me", basicHeader("alice@example.com", "secret"), true))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("internal provider error status = %d, want 503 (%s)", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get(basic.HeaderName); got != "" {
		t.Errorf("internal provider error set challenge header %q", got)
	}
}
