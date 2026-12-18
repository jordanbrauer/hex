package sessionhttp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/file"
	"github.com/jordanbrauer/hex/session/http"
	"github.com/jordanbrauer/hex/web"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newManager(t *testing.T, opts session.Options) *session.Manager {
	t.Helper()

	store, err := file.New(file.Options{Dir: filepath.Join(t.TempDir(), "sessions")})
	if err != nil {
		t.Fatalf("file.New: %v", err)
	}

	manager, err := session.New(store, opts)
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	return manager
}

func newServer(t *testing.T, mw *sessionhttp.Middleware, setup func(*echo.Echo)) *web.Server {
	t.Helper()

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().Use(mw.Handler())

	if setup != nil {
		setup(srv.Echo())
	}

	return srv
}

func request(srv *web.Server, method, path string, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func problem(t *testing.T, rec *httptest.ResponseRecorder) web.Problem {
	t.Helper()

	var p web.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem: %v\n%s", err, rec.Body.String())
	}

	return p
}

func inboundCookie(name, value string) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

func namedCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

//nolint:gocognit // flat end-to-end assertions over one session request sequence.
func TestMiddleware_loadsSavesAndExposesSecureDefaultCookie(t *testing.T) {
	manager := newManager(t, session.Options{})
	mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, mw, func(e *echo.Echo) {
		e.GET("/show", func(c *echo.Context) error {
			sess, ok := sessionhttp.FromContext(c.Request().Context())
			if !ok {
				return c.String(http.StatusOK, "none")
			}

			value, _ := sess.Get("user_id")

			return c.String(http.StatusOK, value.(string))
		})
		e.POST("/start", func(c *echo.Context) error {
			sess, err := sessionhttp.GetOrCreate(c)
			if err != nil {
				return err
			}

			if err := sess.Set("user_id", "42"); err != nil {
				return err
			}

			cfg, ok := sessionhttp.CookieConfigFromContext(c.Request().Context())
			if !ok || cfg.Name != session.DefaultCookieName {
				return errors.New("cookie config missing from context")
			}

			return c.NoContent(http.StatusNoContent)
		})
	})

	anonymous := request(srv, http.MethodGet, "/show", nil, nil)
	if anonymous.Code != http.StatusOK || anonymous.Body.String() != "none" {
		t.Fatalf("anonymous GET /show = %d %q", anonymous.Code, anonymous.Body.String())
	}

	if len(anonymous.Result().Cookies()) != 0 {
		t.Fatalf("anonymous request set cookies: %v", anonymous.Result().Cookies())
	}

	started := request(srv, http.MethodPost, "/start", nil, nil)
	if started.Code != http.StatusNoContent {
		t.Fatalf("POST /start = %d %s", started.Code, started.Body.String())
	}

	cookie := namedCookie(started, session.DefaultCookieName)
	if cookie == nil {
		t.Fatal("session cookie not set")
	}

	if cookie.Path != "/" || !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Domain != "" {
		t.Errorf("cookie attrs = %+v, want secure defaults", cookie)
	}

	if len(cookie.Value) != 43 || session.ValidateID(cookie.Value) != nil {
		t.Errorf("cookie value = %q, want a valid 43-char session ID", cookie.Value)
	}

	if cookie.MaxAge <= 0 || cookie.Expires.IsZero() {
		t.Errorf("cookie expiry = maxAge %d expires %v, want bounded lifetime", cookie.MaxAge, cookie.Expires)
	}

	loaded, err := manager.Load(context.Background(), cookie.Value)
	if err != nil {
		t.Fatalf("manager.Load(cookie ID): %v", err)
	}

	if value, ok := loaded.Get("user_id"); !ok || value != "42" {
		t.Errorf("stored user_id = %v, %v; want 42", value, ok)
	}

	shown := request(srv, http.MethodGet, "/show", []*http.Cookie{cookie}, nil)
	if shown.Code != http.StatusOK || shown.Body.String() != "42" {
		t.Errorf("GET /show = %d %q, want 42", shown.Code, shown.Body.String())
	}
}

func TestMiddleware_configurableCookieAndValidation(t *testing.T) {
	manager := newManager(t, session.Options{})
	cookieCfg := session.DefaultCookieConfig()
	cookieCfg.Name = "app_session"
	cookieCfg.Path = "/app"
	cookieCfg.Domain = "example.com"
	cookieCfg.Secure = false
	cookieCfg.HTTPOnly = false
	cookieCfg.SameSite = session.SameSiteStrict

	mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager, Cookie: cookieCfg})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, mw, func(e *echo.Echo) {
		e.GET("/start", func(c *echo.Context) error {
			if _, err := sessionhttp.GetOrCreate(c); err != nil {
				return err
			}

			return c.NoContent(http.StatusNoContent)
		})
	})
	rec := request(srv, http.MethodGet, "/start", nil, nil)
	cookie := namedCookie(rec, "app_session")
	if cookie == nil {
		t.Fatal("custom session cookie not set")
	}

	if cookie.Path != "/app" || cookie.Domain != "example.com" || cookie.Secure || cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("custom cookie attrs = %+v", cookie)
	}

	if rec := request(srv, http.MethodGet, "/start", nil, nil); namedCookie(rec, session.DefaultCookieName) != nil {
		t.Error("default cookie name set despite custom name")
	}

	cases := []struct {
		name string
		opts sessionhttp.Options
	}{
		{"nil manager", sessionhttp.Options{}},
		{"bad cookie name", sessionhttp.Options{Manager: manager, Cookie: session.CookieConfig{Name: "bad;name", Path: "/", Secure: true, SameSite: session.SameSiteLax}}},
		{"insecure none", sessionhttp.Options{Manager: manager, Cookie: session.CookieConfig{Name: "hex_session", Path: "/", Secure: false, SameSite: session.SameSiteNone}}},
		{"negative header limit", sessionhttp.Options{Manager: manager, MaxCookieHeaderBytes: -1}},
		{"negative value limit", sessionhttp.Options{Manager: manager, MaxCookieValueBytes: -1}},
		{"negative cookie count", sessionhttp.Options{Manager: manager, MaxCookies: -1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := sessionhttp.New(tc.opts); !errors.Is(err, session.ErrInvalidConfig) {
				t.Errorf("New error = %v, want session.ErrInvalidConfig", err)
			}
		})
	}
}

//nolint:gocognit,funlen // flat assertions covering cookie rotation, old-ID invalidation, and hooks.
func TestMiddleware_regenerateRotatesCookieAndInvalidatesOldSession(t *testing.T) {
	manager := newManager(t, session.Options{})
	var created, regenerated []string

	mw, err := sessionhttp.New(sessionhttp.Options{
		Manager: manager,
		Hooks: sessionhttp.Hooks{
			OnCreate: func(_ context.Context, sess *session.Session) error {
				created = append(created, sess.ID())

				return nil
			},
			OnRegenerate: func(_ context.Context, sess *session.Session) error {
				regenerated = append(regenerated, sess.ID())

				return nil
			},
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, mw, func(e *echo.Echo) {
		start := func(c *echo.Context) error {
			sess, err := sessionhttp.GetOrCreate(c)
			if err != nil {
				return err
			}

			if err := sess.Set("user_id", "7"); err != nil {
				return err
			}

			return c.NoContent(http.StatusNoContent)
		}

		e.POST("/start", start)
		e.POST("/rotate", func(c *echo.Context) error {
			if _, err := sessionhttp.Regenerate(c); err != nil {
				return err
			}

			return c.NoContent(http.StatusNoContent)
		})
		e.GET("/show", func(c *echo.Context) error {
			sess, ok := sessionhttp.FromContext(c.Request().Context())
			if !ok {
				return c.String(http.StatusOK, "none")
			}

			value, _ := sess.Get("user_id")

			return c.String(http.StatusOK, value.(string))
		})
	})

	started := request(srv, http.MethodPost, "/start", nil, nil)
	oldCookie := namedCookie(started, session.DefaultCookieName)
	if oldCookie == nil {
		t.Fatal("session cookie not set")
	}

	if len(created) != 1 || created[0] != oldCookie.Value {
		t.Errorf("OnCreate calls = %v, want [%s]", created, oldCookie.Value)
	}

	rotated := request(srv, http.MethodPost, "/rotate", []*http.Cookie{oldCookie}, nil)
	if rotated.Code != http.StatusNoContent {
		t.Fatalf("POST /rotate = %d %s", rotated.Code, rotated.Body.String())
	}

	newCookie := namedCookie(rotated, session.DefaultCookieName)
	if newCookie == nil {
		t.Fatal("rotated session cookie not set")
	}

	if newCookie.Value == oldCookie.Value {
		t.Fatal("Regenerate did not rotate the cookie value")
	}

	if len(regenerated) != 1 || regenerated[0] != newCookie.Value {
		t.Errorf("OnRegenerate calls = %v, want [%s]", regenerated, newCookie.Value)
	}

	if len(created) != 1 {
		t.Errorf("OnCreate calls after regenerate = %d, want 1", len(created))
	}

	if _, err := manager.Load(context.Background(), oldCookie.Value); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("old session Load = %v, want session.ErrNotFound", err)
	}

	shown := request(srv, http.MethodGet, "/show", []*http.Cookie{newCookie}, nil)
	if shown.Code != http.StatusOK || shown.Body.String() != "7" {
		t.Errorf("new cookie GET /show = %d %q, want preserved value 7", shown.Code, shown.Body.String())
	}

	oldShown := request(srv, http.MethodGet, "/show", []*http.Cookie{oldCookie}, nil)
	if oldShown.Code != http.StatusOK || oldShown.Body.String() != "none" {
		t.Errorf("old cookie GET /show = %d %q, want anonymous", oldShown.Code, oldShown.Body.String())
	}

	cleared := namedCookie(oldShown, session.DefaultCookieName)
	if cleared == nil || cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Errorf("old cookie not cleared: %+v", cleared)
	}
}

//nolint:gocognit // shared loop asserts logout and destroy helper equivalents.
func TestMiddleware_logoutDestroysSessionAndExpiresCookie(t *testing.T) {
	manager := newManager(t, session.Options{})
	var destroyed []string

	mw, err := sessionhttp.New(sessionhttp.Options{
		Manager: manager,
		Hooks: sessionhttp.Hooks{
			OnDestroy: func(_ context.Context, sess *session.Session) error {
				destroyed = append(destroyed, sess.ID())

				return nil
			},
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, mw, func(e *echo.Echo) {
		e.POST("/start", func(c *echo.Context) error {
			if _, err := sessionhttp.GetOrCreate(c); err != nil {
				return err
			}

			return c.NoContent(http.StatusNoContent)
		})
		e.POST("/logout", func(c *echo.Context) error {
			if err := sessionhttp.Logout(c); err != nil {
				return err
			}

			return c.NoContent(http.StatusNoContent)
		})
		e.POST("/destroy", func(c *echo.Context) error {
			if err := sessionhttp.Destroy(c); err != nil {
				return err
			}

			return c.NoContent(http.StatusNoContent)
		})
		e.GET("/show", func(c *echo.Context) error {
			if _, ok := sessionhttp.FromContext(c.Request().Context()); ok {
				return c.String(http.StatusOK, "active")
			}

			return c.String(http.StatusOK, "none")
		})
	})

	for _, path := range []string{"/logout", "/destroy"} {
		t.Run(path, func(t *testing.T) {
			started := request(srv, http.MethodPost, "/start", nil, nil)
			cookie := namedCookie(started, session.DefaultCookieName)
			if cookie == nil {
				t.Fatal("session cookie not set")
			}

			loggedOut := request(srv, http.MethodPost, path, []*http.Cookie{cookie}, nil)
			if loggedOut.Code != http.StatusNoContent {
				t.Fatalf("POST %s = %d %s", path, loggedOut.Code, loggedOut.Body.String())
			}

			cleared := namedCookie(loggedOut, session.DefaultCookieName)
			if cleared == nil || cleared.MaxAge >= 0 || cleared.Value != "" {
				t.Errorf("logout cookie = %+v, want expired deletion cookie", cleared)
			}

			if _, err := manager.Load(context.Background(), cookie.Value); !errors.Is(err, session.ErrNotFound) {
				t.Errorf("manager.Load after logout = %v, want ErrNotFound", err)
			}

			shown := request(srv, http.MethodGet, "/show", []*http.Cookie{cookie}, nil)
			if shown.Code != http.StatusOK || shown.Body.String() != "none" {
				t.Errorf("GET /show after logout = %d %q, want none", shown.Code, shown.Body.String())
			}
		})
	}

	if len(destroyed) != 2 {
		t.Errorf("OnDestroy calls = %d, want 2", len(destroyed))
	}
}

func TestMiddleware_malformedIDSessionCookieClearsAndStaysAnonymous(t *testing.T) {
	manager := newManager(t, session.Options{})
	mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, mw, func(e *echo.Echo) {
		e.GET("/show", func(c *echo.Context) error {
			if _, ok := sessionhttp.FromContext(c.Request().Context()); ok {
				return c.String(http.StatusOK, "active")
			}

			return c.String(http.StatusOK, "none")
		})
	})

	rec := request(srv, http.MethodGet, "/show", []*http.Cookie{inboundCookie(session.DefaultCookieName, "not-a-valid-session-id")}, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "none" {
		t.Fatalf("malformed cookie response = %d %q, want anonymous 200", rec.Code, rec.Body.String())
	}

	cleared := namedCookie(rec, session.DefaultCookieName)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("malformed cookie not cleared: %+v", cleared)
	}
}

func TestMiddleware_expiredSessionCookieClearsAndRemovesRecord(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	manager := newManager(t, session.Options{Lifetime: time.Hour, IdleTimeout: time.Hour, Clock: clock.Now})
	mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, mw, func(e *echo.Echo) {
		e.GET("/start", func(c *echo.Context) error {
			if _, err := sessionhttp.GetOrCreate(c); err != nil {
				return err
			}

			return c.NoContent(http.StatusNoContent)
		})
		e.GET("/show", func(c *echo.Context) error {
			if _, ok := sessionhttp.FromContext(c.Request().Context()); ok {
				return c.String(http.StatusOK, "active")
			}

			return c.String(http.StatusOK, "none")
		})
	})

	started := request(srv, http.MethodGet, "/start", nil, nil)
	cookie := namedCookie(started, session.DefaultCookieName)
	if cookie == nil {
		t.Fatal("session cookie not set")
	}

	clock.now = clock.now.Add(2 * time.Hour)

	rec := request(srv, http.MethodGet, "/show", []*http.Cookie{cookie}, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "none" {
		t.Fatalf("expired cookie response = %d %q, want anonymous 200", rec.Code, rec.Body.String())
	}

	cleared := namedCookie(rec, session.DefaultCookieName)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("expired cookie not cleared: %+v", cleared)
	}

	if _, err := manager.Load(context.Background(), cookie.Value); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("expired record Load = %v, want ErrNotFound", err)
	}
}

//nolint:gocognit // independent cookie limit subtests share fixture setup.
func TestMiddleware_oversizedCookieFailsClosed(t *testing.T) {
	t.Run("value limit returns canonical 400 and clears cookie", func(t *testing.T) {
		manager := newManager(t, session.Options{})
		mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager, MaxCookieValueBytes: 10})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		id, err := session.NewID()
		if err != nil {
			t.Fatalf("NewID: %v", err)
		}

		srv := newServer(t, mw, nil)
		rec := request(srv, http.MethodGet, "/", []*http.Cookie{inboundCookie(session.DefaultCookieName, id)}, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("oversized cookie status = %d, want 400: %s", rec.Code, rec.Body.String())
		}

		p := problem(t, rec)
		if p.Code != "session.http.cookie_too_large" || p.Kind != "invalid_argument" {
			t.Errorf("problem = code %q kind %q", p.Code, p.Kind)
		}

		if strings.Contains(rec.Body.String(), id) {
			t.Error("problem body leaked cookie value")
		}

		if cleared := namedCookie(rec, session.DefaultCookieName); cleared == nil || cleared.MaxAge >= 0 {
			t.Errorf("oversized cookie not cleared: %+v", cleared)
		}
	})

	t.Run("header limit returns canonical 400", func(t *testing.T) {
		manager := newManager(t, session.Options{})
		mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager, MaxCookieHeaderBytes: 12})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		srv := newServer(t, mw, nil)
		rec := request(srv, http.MethodGet, "/", []*http.Cookie{inboundCookie(session.DefaultCookieName, "long-enough-value")}, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("oversized header status = %d, want 400", rec.Code)
		}

		if p := problem(t, rec); p.Code != "session.http.cookie_too_large" {
			t.Errorf("problem code = %q, want session.http.cookie_too_large", p.Code)
		}
	})

	t.Run("split Cookie header lines are summed against the header limit", func(t *testing.T) {
		manager := newManager(t, session.Options{})
		mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager, MaxCookieHeaderBytes: 20})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		srv := newServer(t, mw, nil)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Add("Cookie", "a=1234567890")
		req.Header.Add("Cookie", "b=1234567890")
		rec := httptest.NewRecorder()
		srv.Echo().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("split oversized header status = %d, want 400", rec.Code)
		}

		if p := problem(t, rec); p.Code != "session.http.cookie_too_large" {
			t.Errorf("problem code = %q, want session.http.cookie_too_large", p.Code)
		}
	})
}

func TestMiddleware_cookieCountAndDuplicateSessionCookiesFailClosed(t *testing.T) {
	t.Run("too many cookies returns canonical 400", func(t *testing.T) {
		manager := newManager(t, session.Options{})
		mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager, MaxCookies: 2})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		srv := newServer(t, mw, nil)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(inboundCookie("a", "1"))
		req.AddCookie(inboundCookie("b", "2"))
		req.AddCookie(inboundCookie("c", "3"))
		rec := httptest.NewRecorder()
		srv.Echo().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("too many cookies status = %d, want 400", rec.Code)
		}

		if p := problem(t, rec); p.Code != "session.http.too_many_cookies" {
			t.Errorf("problem code = %q, want session.http.too_many_cookies", p.Code)
		}
	})

	t.Run("duplicate session cookies return canonical 400", func(t *testing.T) {
		manager := newManager(t, session.Options{})
		mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		idOne, _ := session.NewID()
		idTwo, _ := session.NewID()
		srv := newServer(t, mw, nil)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Add("Cookie", session.DefaultCookieName+"="+idOne)
		req.Header.Add("Cookie", session.DefaultCookieName+"="+idTwo)
		rec := httptest.NewRecorder()
		srv.Echo().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("duplicate cookie status = %d, want 400", rec.Code)
		}

		if p := problem(t, rec); p.Code != "session.http.invalid_cookie" {
			t.Errorf("problem code = %q, want session.http.invalid_cookie", p.Code)
		}
	})
}

func TestMiddleware_persistsSessionMutationsWhenHandlerReturnsError(t *testing.T) {
	manager := newManager(t, session.Options{})
	mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	srv := newServer(t, mw, func(e *echo.Echo) {
		e.POST("/fail", func(c *echo.Context) error {
			sess, err := sessionhttp.GetOrCreate(c)
			if err != nil {
				return err
			}

			if err := sess.Set("flash", "saved"); err != nil {
				return err
			}

			return errors.New("handler failed")
		})
	})

	rec := request(srv, http.MethodPost, "/fail", nil, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("POST /fail status = %d, want handler's 500: %s", rec.Code, rec.Body.String())
	}

	cookie := namedCookie(rec, session.DefaultCookieName)
	if cookie == nil {
		t.Fatal("session cookie not set")
	}

	loaded, err := manager.Load(context.Background(), cookie.Value)
	if err != nil {
		t.Fatalf("manager.Load after error: %v", err)
	}

	if got, ok := loaded.Get("flash"); !ok || got != "saved" {
		t.Errorf("saved flash = %v, %v; want saved after handler error", got, ok)
	}
}

//nolint:gocognit,funlen // independent save/helper error subtests share fixture setup.
func TestMiddleware_sessionBoundsAndHelperErrorsAreCanonical(t *testing.T) {
	t.Run("save limit failure surfaces canonical session error", func(t *testing.T) {
		manager := newManager(t, session.Options{MaxBytes: 128})
		mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		srv := newServer(t, mw, func(e *echo.Echo) {
			e.POST("/big", func(c *echo.Context) error {
				sess, err := sessionhttp.GetOrCreate(c)
				if err != nil {
					return err
				}

				if err := sess.Set("blob", strings.Repeat("x", 300)); err != nil {
					return err
				}

				return nil
			})
		})

		rec := request(srv, http.MethodPost, "/big", nil, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /big status = %d, want 400: %s", rec.Code, rec.Body.String())
		}

		if p := problem(t, rec); p.Code != "session.too_large" {
			t.Errorf("problem code = %q, want session.too_large", p.Code)
		}
	})

	t.Run("Save with no session returns no_session", func(t *testing.T) {
		manager := newManager(t, session.Options{})
		mw, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		srv := newServer(t, mw, func(e *echo.Echo) {
			e.POST("/save-none", sessionhttp.Save)
			e.POST("/save", func(c *echo.Context) error {
				sess, err := sessionhttp.GetOrCreate(c)
				if err != nil {
					return err
				}

				if err := sess.Set("saved", "yes"); err != nil {
					return err
				}

				return sessionhttp.Save(c)
			})
		})

		rec := request(srv, http.MethodPost, "/save-none", nil, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /save-none status = %d, want 400", rec.Code)
		}

		if p := problem(t, rec); p.Code != "session.http.no_session" {
			t.Errorf("problem code = %q, want session.http.no_session", p.Code)
		}

		saved := request(srv, http.MethodPost, "/save", nil, nil)
		if saved.Code != http.StatusOK {
			t.Fatalf("POST /save status = %d: %s", saved.Code, saved.Body.String())
		}

		cookie := namedCookie(saved, session.DefaultCookieName)
		if cookie == nil {
			t.Fatal("saved session cookie missing")
		}

		loaded, err := manager.Load(context.Background(), cookie.Value)
		if err != nil {
			t.Fatalf("Load saved session: %v", err)
		}

		if got, ok := loaded.Get("saved"); !ok || got != "yes" {
			t.Errorf("saved value = %v, %v", got, ok)
		}
	})

	t.Run("helpers without middleware return middleware_missing", func(t *testing.T) {
		srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true, HealthPath: "-", ReadyPath: "-"})
		srv.Echo().GET("/missing", func(c *echo.Context) error {
			if _, ok := sessionhttp.FromContext(c.Request().Context()); ok {
				return errors.New("unexpected session")
			}

			_, err := sessionhttp.GetOrCreate(c)

			return err
		})

		rec := request(srv, http.MethodGet, "/missing", nil, nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
		}

		if p := problem(t, rec); p.Code != "session.http.middleware_missing" {
			t.Errorf("problem code = %q, want session.http.middleware_missing", p.Code)
		}
	})
}
