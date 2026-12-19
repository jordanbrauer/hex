package authhttp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/auth/http"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/log"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/file"
	"github.com/jordanbrauer/hex/session/http"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/csrf"
)

type testUser struct {
	ID    string
	Email string
}

type fakeProvider struct {
	mu        sync.Mutex
	users     map[string]*testUser
	passwords map[string]string
	findCalls int
	authCalls int
	findErr   error
	authErr   error
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{
		users: map[string]*testUser{
			"u-1": {ID: "u-1", Email: "alice@example.com"},
			"u-2": {ID: "u-2", Email: "bob@example.com"},
		},
		passwords: map[string]string{
			"alice@example.com": "secret",
			"bob@example.com":   "hunter2",
		},
	}
}

func (p *fakeProvider) remove(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	delete(p.users, id)
}

func (p *fakeProvider) setFindErr(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.findErr = err
}

func (p *fakeProvider) counts() (find, authenticate int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.findCalls, p.authCalls
}

func (p *fakeProvider) FindByID(_ context.Context, id string) (*testUser, auth.Principal, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.findCalls++
	if p.findErr != nil {
		return nil, auth.Principal{}, p.findErr
	}

	user, ok := p.users[id]
	if !ok {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	return user, auth.NewUserPrincipal(user.ID, []string{"member"}, map[string]any{"email": user.Email}), nil
}

func (p *fakeProvider) Authenticate(_ context.Context, identifier, password string) (*testUser, auth.Principal, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.authCalls++
	if p.authErr != nil {
		return nil, auth.Principal{}, p.authErr
	}

	want, ok := p.passwords[identifier]
	if !ok || want != password {
		return nil, auth.Principal{}, auth.ErrInvalidCredentials
	}

	for _, user := range p.users {
		if user.Email == identifier {
			return user, auth.NewUserPrincipal(user.ID, []string{"member"}, map[string]any{"email": user.Email}), nil
		}
	}

	return nil, auth.Principal{}, auth.ErrInvalidCredentials
}

func (p *fakeProvider) SetPasswordHash(context.Context, string, string) error { return nil }

var (
	_ auth.UserProvider[testUser]     = (*fakeProvider)(nil)
	_ auth.PasswordProvider[testUser] = (*fakeProvider)(nil)
)

type lookupOnlyProvider struct {
	user *testUser
}

func (p *lookupOnlyProvider) FindByID(context.Context, string) (*testUser, auth.Principal, error) {
	return p.user, auth.NewUserPrincipal(p.user.ID, nil, nil), nil
}

type stack struct {
	server    *web.Server
	manager   *session.Manager
	guard     *authhttp.SessionGuard[testUser]
	provider  *fakeProvider
	csrfMW    *csrf.Middleware
	sessionMW *sessionhttp.Middleware
}

type stackOptions struct {
	modifyGuard func(*authhttp.SessionOptions[testUser])
	withCSRF    bool
	provider    auth.UserProvider[testUser]
	passwords   auth.PasswordProvider[testUser]
}

//nolint:gocognit,funlen // builds the shared Echo stack plus its route matrix.
func newStack(t *testing.T, opts stackOptions) *stack {
	t.Helper()

	store, err := file.New(file.Options{Dir: filepath.Join(t.TempDir(), "sessions")})
	if err != nil {
		t.Fatalf("file.New: %v", err)
	}

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	sessionMW, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
	if err != nil {
		t.Fatalf("sessionhttp.New: %v", err)
	}

	fake, _ := opts.provider.(*fakeProvider)

	guardOpts := authhttp.SessionOptions[testUser]{
		Provider:  opts.provider,
		Passwords: opts.passwords,
	}
	if guardOpts.Provider == nil && fake != nil {
		guardOpts.Provider = fake
		guardOpts.Passwords = fake
	}

	if opts.modifyGuard != nil {
		opts.modifyGuard(&guardOpts)
	}

	guard, err := authhttp.NewSessionGuard(guardOpts)
	if err != nil {
		t.Fatalf("NewSessionGuard: %v", err)
	}

	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		HealthPath:       "-",
		ReadyPath:        "-",
	})
	srv.Echo().Use(sessionMW.Handler())

	s := &stack{
		server:    srv,
		manager:   manager,
		guard:     guard,
		provider:  fake,
		sessionMW: sessionMW,
	}

	if opts.withCSRF {
		csrfMW, err := csrf.New(csrf.Options{XSRFCookie: true})
		if err != nil {
			t.Fatalf("csrf.New: %v", err)
		}

		s.csrfMW = csrfMW
		srv.Echo().Use(csrfMW.Handler())

		srv.Echo().GET("/token", func(c *echo.Context) error {
			token, err := csrf.Token(c)
			if err != nil {
				return err
			}

			return c.String(http.StatusOK, token)
		})
	}

	srv.Echo().POST("/login", func(c *echo.Context) error {
		user, principal, err := guard.Attempt(c, auth.Credentials{
			Identifier: c.QueryParam("identifier"),
			Password:   c.QueryParam("password"),
		})
		if err != nil {
			return err
		}

		return c.JSON(http.StatusOK, map[string]string{
			"principal": principal.ID,
			"user":      user.ID,
		})
	}, guard.Optional())

	srv.Echo().GET("/direct-login", func(c *echo.Context) error {
		user := &testUser{ID: "u-2", Email: "bob@example.com"}
		principal := auth.NewUserPrincipal(user.ID, []string{"member"}, nil)

		if err := guard.Login(c, user, principal); err != nil {
			return err
		}

		return c.String(http.StatusOK, user.ID)
	})

	srv.Echo().GET("/invalid-login", func(c *echo.Context) error {
		return guard.Login(c, nil, auth.NewUserPrincipal("u-2", nil, nil))
	})

	srv.Echo().POST("/logout", func(c *echo.Context) error {
		if err := guard.Logout(c); err != nil {
			return err
		}

		return c.NoContent(http.StatusNoContent)
	}, guard.Optional())

	srv.Echo().GET("/public", func(c *echo.Context) error {
		principal, ok := auth.PrincipalFrom(c.Request().Context())
		if !ok {
			return fmt.Errorf("principal missing from context")
		}

		if !principal.IsAuthenticated() {
			return c.String(http.StatusOK, "anonymous")
		}

		user, ok := auth.User[testUser](c.Request().Context())
		if !ok {
			return fmt.Errorf("typed user missing from context")
		}

		return c.String(http.StatusOK, "user:"+principal.ID+":"+user.Email)
	}, guard.Optional())

	srv.Echo().GET("/private", func(c *echo.Context) error {
		principal, _ := auth.PrincipalFrom(c.Request().Context())

		return c.String(http.StatusOK, "ok:"+principal.ID)
	}, guard.Require())

	srv.Echo().GET("/correlation", func(c *echo.Context) error {
		return c.String(http.StatusOK, log.PrincipalFromContext(c.Request().Context()))
	}, guard.Optional())

	srv.Echo().GET("/authorize", func(c *echo.Context) error {
		return auth.CheckNamed(c.Request().Context(), "reports.export")
	}, guard.Require())

	return s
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

func responseCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

func do(s *stack, method, path string, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	s.server.Echo().ServeHTTP(rec, req)

	return rec
}

func doFrom(s *stack, remoteAddr, method, path string, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = remoteAddr
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	s.server.Echo().ServeHTTP(rec, req)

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

//nolint:gocognit // end-to-end sequence: token, login rotation, CSRF rotation, authenticated access.
func TestSessionGuard_attemptRotatesSessionRotatesCSRFAndSetsContext(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider, withCSRF: true})

	tokenRec := do(s, http.MethodGet, "/token", nil, nil)
	if tokenRec.Code != http.StatusOK {
		t.Fatalf("GET /token = %d %s", tokenRec.Code, tokenRec.Body.String())
	}

	oldToken := tokenRec.Body.String()
	oldSession := responseCookie(tokenRec, session.DefaultCookieName)
	oldXSRF := responseCookie(tokenRec, csrf.DefaultXSRFCookieName)
	if oldSession == nil || oldXSRF == nil {
		t.Fatal("token response did not set session and XSRF cookies")
	}

	if _, err := s.manager.Load(context.Background(), oldSession.Value); err != nil {
		t.Fatalf("load pre-login session: %v", err)
	}

	loginRec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", []*http.Cookie{oldSession}, map[string]string{
		csrf.HeaderName: oldToken,
	})

	if loginRec.Code != http.StatusOK {
		t.Fatalf("POST /login = %d %s", loginRec.Code, loginRec.Body.String())
	}

	var body map[string]string
	if err := json.Unmarshal(loginRec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode login body: %v", err)
	}

	if body["principal"] != "u-1" || body["user"] != "u-1" {
		t.Errorf("login body = %v, want u-1/u-1", body)
	}

	if strings.Contains(loginRec.Body.String(), "secret") {
		t.Errorf("login response leaked password: %s", loginRec.Body.String())
	}

	newSession := responseCookie(loginRec, session.DefaultCookieName)
	if newSession == nil {
		t.Fatal("login did not set a rotated session cookie")
	}

	if newSession.Value == oldSession.Value {
		t.Fatal("login did not rotate the session ID")
	}

	if _, err := s.manager.Load(context.Background(), oldSession.Value); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("old session still loads after login: %v", err)
	}

	loaded, err := s.manager.Load(context.Background(), newSession.Value)
	if err != nil {
		t.Fatalf("load rotated session: %v", err)
	}

	if got, ok := loaded.Get(authhttp.SessionUserKey); !ok || got != "u-1" {
		t.Errorf("session user key = %v/%v, want u-1/true", got, ok)
	}

	newTokenValue, _ := loaded.Get(csrf.SessionKey)
	// The old token lived in the destroyed old session, so the rotated session
	// must carry a different CSRF token.
	if newTokenValue == oldToken || newTokenValue == "" {
		t.Errorf("CSRF token after login = %v, want rotated token != old token", newTokenValue)
	}

	newXSRF := responseCookie(loginRec, csrf.DefaultXSRFCookieName)
	if newXSRF == nil || newXSRF.Value == oldXSRF.Value || newXSRF.Value != newTokenValue {
		t.Errorf("login XSRF cookie = %+v, want rotated value matching session token %q", newXSRF, newTokenValue)
	}

	privateRec := do(s, http.MethodGet, "/private", []*http.Cookie{newSession}, nil)
	if privateRec.Code != http.StatusOK || privateRec.Body.String() != "ok:u-1" {
		t.Fatalf("GET /private = %d %q", privateRec.Code, privateRec.Body.String())
	}

	publicRec := do(s, http.MethodGet, "/public", []*http.Cookie{newSession}, nil)
	if publicRec.Code != http.StatusOK || publicRec.Body.String() != "user:u-1:alice@example.com" {
		t.Fatalf("GET /public = %d %q", publicRec.Code, publicRec.Body.String())
	}
}

//nolint:gocognit // end-to-end logout sequence with CSRF clear assertions.
func TestSessionGuard_logoutDestroysSessionAndClearsCSRF(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider, withCSRF: true})

	tokenRec := do(s, http.MethodGet, "/token", nil, nil)
	oldSession := responseCookie(tokenRec, session.DefaultCookieName)
	oldToken := tokenRec.Body.String()

	loginRec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", []*http.Cookie{oldSession}, map[string]string{
		csrf.HeaderName: oldToken,
	})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("POST /login = %d %s", loginRec.Code, loginRec.Body.String())
	}

	sessionCookie := responseCookie(loginRec, session.DefaultCookieName)
	newXSRF := responseCookie(loginRec, csrf.DefaultXSRFCookieName)
	if sessionCookie == nil || newXSRF == nil {
		t.Fatal("login cookies missing")
	}

	logoutRec := do(s, http.MethodPost, "/logout", []*http.Cookie{sessionCookie}, map[string]string{
		csrf.HeaderName: newXSRF.Value,
	})
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("POST /logout = %d %s", logoutRec.Code, logoutRec.Body.String())
	}

	if _, err := s.manager.Load(context.Background(), sessionCookie.Value); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("session still loads after logout: %v", err)
	}

	cleared := responseCookie(logoutRec, session.DefaultCookieName)
	if cleared == nil || cleared.MaxAge != -1 {
		t.Errorf("logout session cookie = %+v, want expired cookie", cleared)
	}

	clearedXSRF := responseCookie(logoutRec, csrf.DefaultXSRFCookieName)
	if clearedXSRF == nil || clearedXSRF.MaxAge != -1 {
		t.Errorf("logout XSRF cookie = %+v, want expired cookie", clearedXSRF)
	}

	publicRec := do(s, http.MethodGet, "/public", []*http.Cookie{sessionCookie}, nil)
	if publicRec.Code != http.StatusOK || publicRec.Body.String() != "anonymous" {
		t.Fatalf("GET /public after logout = %d %q", publicRec.Code, publicRec.Body.String())
	}

	privateRec := do(s, http.MethodGet, "/private", []*http.Cookie{sessionCookie}, nil)
	if privateRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /private after logout = %d, want 401", privateRec.Code)
	}
}

func TestSessionGuard_attachesLogPrincipalCorrelation(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider})

	login := do(s, http.MethodGet, "/direct-login", nil, nil)
	cookie := responseCookie(login, session.DefaultCookieName)
	if cookie == nil {
		t.Fatal("login cookie missing")
	}

	rec := do(s, http.MethodGet, "/correlation", []*http.Cookie{cookie}, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "u-2" {
		t.Fatalf("GET /correlation = %d %q, want u-2", rec.Code, rec.Body.String())
	}

	anonymous := do(s, http.MethodGet, "/correlation", nil, nil)
	if anonymous.Code != http.StatusOK || anonymous.Body.String() != "" {
		t.Fatalf("anonymous GET /correlation = %d %q, want empty", anonymous.Code, anonymous.Body.String())
	}
}

func TestSessionGuard_directLoginValidatesAndSetsIdentity(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider})

	rec := do(s, http.MethodGet, "/direct-login", nil, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "u-2" {
		t.Fatalf("GET /direct-login = %d %q", rec.Code, rec.Body.String())
	}

	cookie := responseCookie(rec, session.DefaultCookieName)
	if cookie == nil {
		t.Fatal("direct login did not create session cookie")
	}

	loaded, err := s.manager.Load(context.Background(), cookie.Value)
	if err != nil {
		t.Fatalf("load direct login session: %v", err)
	}

	if got, ok := loaded.Get(authhttp.SessionUserKey); !ok || got != "u-2" {
		t.Errorf("stored user = %v/%v, want u-2", got, ok)
	}

	publicRec := do(s, http.MethodGet, "/public", []*http.Cookie{cookie}, nil)
	if publicRec.Code != http.StatusOK || publicRec.Body.String() != "user:u-2:bob@example.com" {
		t.Fatalf("GET /public = %d %q", publicRec.Code, publicRec.Body.String())
	}

	invalid := do(s, http.MethodGet, "/invalid-login", nil, nil)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("GET /invalid-login = %d, want 400", invalid.Code)
	}

	if p := problem(t, invalid); p.Code != "auth.http.invalid_login" {
		t.Errorf("invalid login problem = %+v, want auth.http.invalid_login", p)
	}

	if len(invalid.Result().Cookies()) != 0 {
		t.Errorf("invalid login set cookies: %v", invalid.Result().Cookies())
	}
}

func TestSessionGuard_middlewareOptionalRequireAnd401vs403Boundary(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider})

	public := do(s, http.MethodGet, "/public", nil, nil)
	if public.Code != http.StatusOK || public.Body.String() != "anonymous" {
		t.Fatalf("anonymous /public = %d %q", public.Code, public.Body.String())
	}

	private := do(s, http.MethodGet, "/private", nil, nil)
	if private.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous /private = %d, want 401", private.Code)
	}

	if p := problem(t, private); p.Code != errors.CodeUnauthorized || p.Kind != errors.KindUnauthorized {
		t.Errorf("anonymous /private problem = %q/%q, want unauthorized", p.Code, p.Kind)
	}

	authorize := do(s, http.MethodGet, "/authorize", nil, nil)
	if authorize.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous /authorize = %d, want 401", authorize.Code)
	}

	login := do(s, http.MethodGet, "/direct-login", nil, nil)
	cookie := responseCookie(login, session.DefaultCookieName)
	if cookie == nil {
		t.Fatal("login cookie missing")
	}

	authorize = do(s, http.MethodGet, "/authorize", []*http.Cookie{cookie}, nil)
	if authorize.Code != http.StatusForbidden {
		t.Fatalf("authenticated /authorize = %d, want 403 from authz, not auth middleware", authorize.Code)
	}

	if p := problem(t, authorize); p.Code != errors.CodeForbidden || p.Kind != errors.KindForbidden {
		t.Errorf("authenticated /authorize problem = %q/%q, want forbidden", p.Code, p.Kind)
	}
}

func TestSessionGuard_staleSessionsAreDestroyedAndBackendErrorsPropagate(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider})

	ctx := context.Background()
	stale, err := s.manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := stale.Set(authhttp.SessionUserKey, "u-2"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := s.manager.Save(ctx, stale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	provider.remove("u-2")

	rec := do(s, http.MethodGet, "/private", []*http.Cookie{inboundCookie(session.DefaultCookieName, stale.ID())}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("stale /private = %d, want 401 (%s)", rec.Code, rec.Body.String())
	}

	if _, err := s.manager.Load(ctx, stale.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("stale session still exists after lookup failure: %v", err)
	}

	if cleared := responseCookie(rec, session.DefaultCookieName); cleared == nil || cleared.MaxAge != -1 {
		t.Errorf("stale request did not clear cookie: %+v", cleared)
	}

	optionalStale, err := s.manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(optional stale): %v", err)
	}

	if err := optionalStale.Set(authhttp.SessionUserKey, "u-2"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := s.manager.Save(ctx, optionalStale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	optional := do(s, http.MethodGet, "/public", []*http.Cookie{inboundCookie(session.DefaultCookieName, optionalStale.ID())}, nil)
	if optional.Code != http.StatusOK || optional.Body.String() != "anonymous" {
		t.Fatalf("optional stale /public = %d %q", optional.Code, optional.Body.String())
	}

	if _, err := s.manager.Load(ctx, optionalStale.ID()); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("optional stale session still exists: %v", err)
	}

	failing, err := s.manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create(failing): %v", err)
	}

	if err := failing.Set(authhttp.SessionUserKey, "u-1"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := s.manager.Save(ctx, failing); err != nil {
		t.Fatalf("Save: %v", err)
	}

	provider.setFindErr(errors.Unavailable("store.down", "store down"))

	rec = do(s, http.MethodGet, "/public", []*http.Cookie{inboundCookie(session.DefaultCookieName, failing.ID())}, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("backend failure /public = %d, want 503 (%s)", rec.Code, rec.Body.String())
	}

	if _, err := s.manager.Load(ctx, failing.ID()); err != nil {
		t.Errorf("backend failure should not destroy a valid session: %v", err)
	}
}

//nolint:gocognit,funlen // throttle matrix covers defaults, failure-only, count-all, and per-key isolation.
func TestSessionGuard_attemptThrottleDefaultsConfigAndNoEnumeration(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider})

	const ip = "203.0.113.10:4444"

	for attempt := 1; attempt <= authhttp.DefaultThrottleLimit; attempt++ {
		rec := doFrom(s, ip, http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401 (%s)", attempt, rec.Code, rec.Body.String())
		}

		if strings.Contains(rec.Body.String(), "wrong") {
			t.Errorf("attempt %d leaked password: %s", attempt, rec.Body.String())
		}
	}

	limited := doFrom(s, ip, http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, nil)
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("throttled attempt = %d, want 429 (%s)", limited.Code, limited.Body.String())
	}

	if p := problem(t, limited); p.Code != errors.CodeRateLimited || p.Kind != errors.KindRateLimited {
		t.Errorf("throttle problem = %q/%q, want rate_limited", p.Code, p.Kind)
	}

	otherUser := doFrom(s, ip, http.MethodPost, "/login?identifier=bob@example.com&password=wrong", nil, nil)
	if otherUser.Code != http.StatusUnauthorized {
		t.Fatalf("other identifier same IP = %d, want 401", otherUser.Code)
	}

	otherIP := doFrom(s, "198.51.100.2:4444", http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, nil)
	if otherIP.Code != http.StatusUnauthorized {
		t.Fatalf("same identifier other IP = %d, want 401", otherIP.Code)
	}

	findBefore, authBefore := provider.counts()
	_ = findBefore
	if authBefore != authhttp.DefaultThrottleLimit+2 {
		t.Errorf("provider auth calls = %d, want %d (blocked attempt must not hit provider)", authBefore, authhttp.DefaultThrottleLimit+2)
	}

	t.Run("configured failure-only limit", func(t *testing.T) {
		provider := newFakeProvider()
		throttle, err := authhttp.NewThrottle(authhttp.ThrottleOptions{Limit: 2, Window: time.Minute, MaxKeys: 16})
		if err != nil {
			t.Fatalf("NewThrottle: %v", err)
		}

		s := newStack(t, stackOptions{
			provider: provider,
			modifyGuard: func(opts *authhttp.SessionOptions[testUser]) {
				opts.Throttle = throttle
			},
		})

		for i := 0; i < 3; i++ {
			rec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("success %d status = %d, want 200 (successes must not consume failure-only budget)", i, rec.Code)
			}
		}

		for i := 0; i < 2; i++ {
			rec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, nil)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("failure %d status = %d, want 401", i, rec.Code)
			}
		}

		rec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, nil)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("third failure status = %d, want 429", rec.Code)
		}
	})

	t.Run("configured count-all attempts", func(t *testing.T) {
		provider := newFakeProvider()
		throttle, err := authhttp.NewThrottle(authhttp.ThrottleOptions{Limit: 2, Window: time.Minute, CountAttempts: true})
		if err != nil {
			t.Fatalf("NewThrottle: %v", err)
		}

		s := newStack(t, stackOptions{
			provider: provider,
			modifyGuard: func(opts *authhttp.SessionOptions[testUser]) {
				opts.Throttle = throttle
			},
		})

		for i := 0; i < 2; i++ {
			rec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("counted attempt %d status = %d, want 200", i, rec.Code)
			}
		}

		rec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil, nil)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("third counted attempt status = %d, want 429", rec.Code)
		}
	})

	t.Run("disabled throttle", func(t *testing.T) {
		provider := newFakeProvider()
		s := newStack(t, stackOptions{
			provider: provider,
			modifyGuard: func(opts *authhttp.SessionOptions[testUser]) {
				opts.DisableThrottle = true
			},
		})

		for i := 0; i < authhttp.DefaultThrottleLimit+3; i++ {
			rec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, nil)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("disabled throttle attempt %d status = %d, want 401", i, rec.Code)
			}
		}
	})
}

func TestSessionGuard_attemptUsesCustomIPFuncAndRejectsEmptyCredentials(t *testing.T) {
	provider := newFakeProvider()
	throttle, err := authhttp.NewThrottle(authhttp.ThrottleOptions{Limit: 2, Window: time.Minute})
	if err != nil {
		t.Fatalf("NewThrottle: %v", err)
	}

	s := newStack(t, stackOptions{
		provider: provider,
		modifyGuard: func(opts *authhttp.SessionOptions[testUser]) {
			opts.Throttle = throttle
			opts.IPFunc = func(c *echo.Context) string {
				return c.Request().Header.Get("X-Test-IP")
			}
		},
	})

	emptyPassword := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=", nil, map[string]string{"X-Test-IP": "a"})
	if emptyPassword.Code != http.StatusUnauthorized {
		t.Fatalf("empty password status = %d, want 401", emptyPassword.Code)
	}

	emptyID := do(s, http.MethodPost, "/login?identifier=&password=secret", nil, map[string]string{"X-Test-IP": "a"})
	if emptyID.Code != http.StatusUnauthorized {
		t.Fatalf("empty identifier status = %d, want 401", emptyID.Code)
	}

	if _, authCalls := provider.counts(); authCalls != 0 {
		t.Fatalf("provider auth calls for empty credentials = %d, want 0", authCalls)
	}

	wrong := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, map[string]string{"X-Test-IP": "a"})
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", wrong.Code)
	}

	blocked := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil, map[string]string{"X-Test-IP": "a"})
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("same IP after two failures = %d, want 429", blocked.Code)
	}

	if _, authCalls := provider.counts(); authCalls != 1 {
		t.Fatalf("provider auth calls after blocked attempt = %d, want 1", authCalls)
	}

	other := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil, map[string]string{"X-Test-IP": "b"})
	if other.Code != http.StatusOK {
		t.Fatalf("other IP status = %d, want 200 (%s)", other.Code, other.Body.String())
	}
}

func TestSessionGuard_credentialErrorsAreGenericAndProviderErrorsPropagate(t *testing.T) {
	provider := newFakeProvider()
	s := newStack(t, stackOptions{provider: provider})

	missing := do(s, http.MethodPost, "/login?identifier=missing@example.com&password=secret", nil, nil)
	wrong := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=wrong", nil, nil)

	if missing.Code != http.StatusUnauthorized || wrong.Code != http.StatusUnauthorized {
		t.Fatalf("missing/wrong status = %d/%d, want 401/401", missing.Code, wrong.Code)
	}

	if missing.Body.String() != wrong.Body.String() {
		t.Errorf("missing and wrong responses differ (enumeration):\nmissing: %s\nwrong: %s", missing.Body.String(), wrong.Body.String())
	}

	if p := problem(t, wrong); p.Detail != auth.ErrInvalidCredentials.Error() {
		t.Errorf("credential failure detail = %q, want generic %q", p.Detail, auth.ErrInvalidCredentials.Error())
	}

	provider.authErr = errors.Unavailable("store.down", "store down")
	rec := do(s, http.MethodPost, "/login?identifier=alice@example.com&password=secret", nil, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("provider backend error status = %d, want 503 (%s)", rec.Code, rec.Body.String())
	}
}

func TestSessionGuard_withoutPasswordProviderReportsMissing(t *testing.T) {
	provider := &lookupOnlyProvider{user: &testUser{ID: "u-1"}}
	s := newStack(t, stackOptions{
		provider: provider,
		modifyGuard: func(opts *authhttp.SessionOptions[testUser]) {
			opts.Provider = provider
			opts.Passwords = nil
		},
	})

	rec := do(s, http.MethodPost, "/login?identifier=u-1&password=secret", nil, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing password provider status = %d, want 503 (%s)", rec.Code, rec.Body.String())
	}

	if p := problem(t, rec); p.Code != "auth.http.password_provider_missing" {
		t.Errorf("problem code = %q, want auth.http.password_provider_missing", p.Code)
	}
}

func TestNewSessionGuardAndThrottleValidateOptions(t *testing.T) {
	if _, err := authhttp.NewSessionGuard(authhttp.SessionOptions[testUser]{}); !errors.Is(err, authhttp.ErrInvalidConfig) {
		t.Errorf("nil provider = %v, want ErrInvalidConfig", err)
	}

	provider := newFakeProvider()
	if _, err := authhttp.NewSessionGuard(authhttp.SessionOptions[testUser]{
		Provider:   provider,
		SessionKey: strings.Repeat("k", 129),
	}); !errors.Is(err, authhttp.ErrInvalidConfig) {
		t.Errorf("long session key = %v, want ErrInvalidConfig", err)
	}

	if _, err := authhttp.NewThrottle(authhttp.ThrottleOptions{Limit: -1}); !errors.Is(err, authhttp.ErrInvalidConfig) {
		t.Errorf("negative limit = %v, want ErrInvalidConfig", err)
	}

	if _, err := authhttp.NewThrottle(authhttp.ThrottleOptions{Window: -time.Second}); !errors.Is(err, authhttp.ErrInvalidConfig) {
		t.Errorf("negative window = %v, want ErrInvalidConfig", err)
	}

	if _, err := authhttp.NewThrottle(authhttp.ThrottleOptions{MaxKeys: -1}); !errors.Is(err, authhttp.ErrInvalidConfig) {
		t.Errorf("negative max keys = %v, want ErrInvalidConfig", err)
	}

	throttle, err := authhttp.NewThrottle(authhttp.DefaultThrottleOptions())
	if err != nil {
		t.Fatalf("NewThrottle(default): %v", err)
	}

	if opts := throttle.Options(); opts.Limit != authhttp.DefaultThrottleLimit || opts.Window != authhttp.DefaultThrottleWindow {
		t.Errorf("default throttle options = %+v", opts)
	}

	guard, err := authhttp.NewSessionGuard(authhttp.SessionOptions[testUser]{Provider: provider, Passwords: provider, DisableThrottle: true})
	if err != nil {
		t.Fatalf("NewSessionGuard: %v", err)
	}

	if guard.SessionKey() != authhttp.SessionUserKey {
		t.Errorf("SessionKey = %q, want %q", guard.SessionKey(), authhttp.SessionUserKey)
	}
}
