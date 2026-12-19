package csrf_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/file"
	"github.com/jordanbrauer/hex/session/http"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/csrf"
)

type stack struct {
	server    *web.Server
	manager   *session.Manager
	sessionMW *sessionhttp.Middleware
	csrfMW    *csrf.Middleware
}

//nolint:gocognit,funlen // builds one shared Echo test stack plus its route matrix.
func newStack(t *testing.T, cookieCfg session.CookieConfig, csrfOpts csrf.Options, webOpts web.Options) *stack {
	t.Helper()

	store, err := file.New(file.Options{Dir: filepath.Join(t.TempDir(), "sessions")})
	if err != nil {
		t.Fatalf("file.New: %v", err)
	}

	manager, err := session.New(store, session.Options{})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	if cookieCfg == (session.CookieConfig{}) {
		cookieCfg = session.DefaultCookieConfig()
	}

	sessionMW, err := sessionhttp.New(sessionhttp.Options{Manager: manager, Cookie: cookieCfg})
	if err != nil {
		t.Fatalf("sessionhttp.New: %v", err)
	}

	csrfMW, err := csrf.New(csrfOpts)
	if err != nil {
		t.Fatalf("csrf.New: %v", err)
	}

	webOpts.DisableLogger = true
	webOpts.DisableRequestID = true
	webOpts.HealthPath = "-"
	webOpts.ReadyPath = "-"

	srv := web.New(webOpts)
	srv.Echo().Use(sessionMW.Handler(), csrfMW.Handler())

	srv.Echo().GET("/token", func(c *echo.Context) error {
		token, err := csrf.Token(c)
		if err != nil {
			return err
		}

		field, err := csrf.Field(c)
		if err != nil {
			return err
		}

		return c.JSON(http.StatusOK, map[string]string{
			"token": token,
			"field": string(field),
		})
	})

	for _, path := range []string{"/login", "/logout", "/submit"} {
		path := path

		srv.Echo().POST(path, func(c *echo.Context) error {
			if path == "/logout" {
				if err := sessionhttp.Logout(c); err != nil {
					return err
				}

				return c.NoContent(http.StatusNoContent)
			}

			return c.String(http.StatusOK, strings.TrimPrefix(path, "/"))
		})
	}

	form := func(c *echo.Context) error {
		return c.String(http.StatusOK, c.FormValue("name"))
	}
	srv.Echo().POST("/form", form)
	srv.Echo().DELETE("/form", form)
	srv.Echo().POST("/rotate", func(c *echo.Context) error {
		if _, err := sessionhttp.Regenerate(c); err != nil {
			return err
		}

		return c.NoContent(http.StatusNoContent)
	})
	srv.Echo().POST("/rotate-error", func(c *echo.Context) error {
		if _, err := sessionhttp.Regenerate(c); err != nil {
			return err
		}

		return errors.New("handler failed after rotate")
	})
	srv.Echo().POST("/rotate-explicit", func(c *echo.Context) error {
		if _, err := sessionhttp.Regenerate(c); err != nil {
			return err
		}

		if _, err := csrf.Rotate(c); err != nil {
			return err
		}

		return c.NoContent(http.StatusNoContent)
	})
	srv.Echo().POST("/clear", func(c *echo.Context) error {
		if err := csrf.Clear(c); err != nil {
			return err
		}

		return c.NoContent(http.StatusNoContent)
	})
	srv.Echo().POST("/webhook", func(c *echo.Context) error {
		return c.String(http.StatusOK, "webhook")
	})

	safe := func(c *echo.Context) error { return c.String(http.StatusOK, "safe") }
	srv.Echo().GET("/safe", safe)
	srv.Echo().HEAD("/safe", safe)
	srv.Echo().OPTIONS("/safe", safe)
	srv.Echo().TRACE("/safe", safe)
	srv.Echo().POST("/safe", safe)

	return &stack{server: srv, manager: manager, sessionMW: sessionMW, csrfMW: csrfMW}
}

func do(srv *web.Server, method, path string, cookies []*http.Cookie, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, path, reader)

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

type tokenResponse struct {
	Token string `json:"token"`
	Field string `json:"field"`
}

func readToken(t *testing.T, rec *httptest.ResponseRecorder) tokenResponse {
	t.Helper()

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /token = %d %s", rec.Code, rec.Body.String())
	}

	var response tokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode token response: %v", err)
	}

	if len(response.Token) != 43 {
		t.Fatalf("token length = %d, want 43: %q", len(response.Token), response.Token)
	}

	return response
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

func startSession(t *testing.T, s *stack) (string, *http.Cookie, *httptest.ResponseRecorder) {
	t.Helper()

	rec := do(s.server, http.MethodGet, "/token", nil, "", nil)
	response := readToken(t, rec)
	cookie := responseCookie(rec, s.sessionMW.Options().Cookie.Name)
	if cookie == nil {
		t.Fatal("session cookie missing from /token response")
	}

	return response.Token, cookie, rec
}

func TestCSRF_tokenAndFieldHelpersUseSessionBoundRandomToken(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{}, web.Options{})

	token, cookie, rec := startSession(t, s)

	if field := readToken(t, rec).Field; field != `<input type="hidden" name="_csrf" value="`+token+`">` {
		t.Errorf("csrf.Field = %q", field)
	}

	if responseCookie(rec, csrf.DefaultXSRFCookieName) != nil {
		t.Error("XSRF cookie set while disabled")
	}

	loaded, err := s.manager.Load(context.Background(), cookie.Value)
	if err != nil {
		t.Fatalf("manager.Load: %v", err)
	}

	if stored, ok := loaded.Get(csrf.SessionKey); !ok || stored != token {
		t.Errorf("session token = %v, %v; want %s", stored, ok, token)
	}

	again := do(s.server, http.MethodGet, "/token", []*http.Cookie{cookie}, "", nil)
	if got := readToken(t, again).Token; got != token {
		t.Errorf("token changed on safe request: %q != %q", got, token)
	}

	first, err := csrf.GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	second, err := csrf.GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	if first == second {
		t.Error("GenerateToken returned the same token twice")
	}
}

func TestCSRF_acceptsValidFormAndHeaderTokens(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{}, web.Options{})
	token, cookie, _ := startSession(t, s)

	form := url.Values{csrf.FieldName: {token}, "name": {"alice"}}.Encode()
	rec := do(s.server, http.MethodPost, "/form", []*http.Cookie{cookie}, form, map[string]string{
		echo.HeaderContentType: echo.MIMEApplicationForm,
	})
	if rec.Code != http.StatusOK || rec.Body.String() != "alice" {
		t.Errorf("form POST = %d %q, want 200 alice", rec.Code, rec.Body.String())
	}

	headered := do(s.server, http.MethodPost, "/submit", []*http.Cookie{cookie}, "", map[string]string{
		csrf.HeaderName: token,
	})
	if headered.Code != http.StatusOK || headered.Body.String() != "submit" {
		t.Errorf("header POST = %d %q, want 200 submit", headered.Code, headered.Body.String())
	}

	login := do(s.server, http.MethodPost, "/login", []*http.Cookie{cookie}, "", map[string]string{
		csrf.HeaderName: token,
	})
	if login.Code != http.StatusOK || login.Body.String() != "login" {
		t.Errorf("login POST with token = %d %q, want 200 login", login.Code, login.Body.String())
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField(csrf.FieldName, token); err != nil {
		t.Fatalf("WriteField: %v", err)
	}

	if err := writer.WriteField("name", "bob"); err != nil {
		t.Fatalf("WriteField: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("multipart close: %v", err)
	}

	multipartRec := do(s.server, http.MethodPost, "/form", []*http.Cookie{cookie}, body.String(), map[string]string{
		echo.HeaderContentType: writer.FormDataContentType(),
	})
	if multipartRec.Code != http.StatusOK || multipartRec.Body.String() != "bob" {
		t.Errorf("multipart POST = %d %q, want 200 bob", multipartRec.Code, multipartRec.Body.String())
	}

	deleteForm := url.Values{csrf.FieldName: {token}, "name": {"delete-carol"}}.Encode()
	deleteRec := do(s.server, http.MethodDelete, "/form", []*http.Cookie{cookie}, deleteForm, map[string]string{
		echo.HeaderContentType: echo.MIMEApplicationForm,
	})
	if deleteRec.Code != http.StatusOK || deleteRec.Body.String() != "delete-carol" {
		t.Errorf("DELETE form POST = %d %q, want 200 delete-carol", deleteRec.Code, deleteRec.Body.String())
	}
}

//nolint:gocognit // table of independent rejection cases asserting no token leakage.
func TestCSRF_rejectsMissingWrongCrossSessionAndCookieOnlyTokensWithoutLeaking(t *testing.T) {
	var reports []web.ErrorReport

	s := newStack(t, session.CookieConfig{}, csrf.Options{XSRFCookie: true}, web.Options{
		ErrorReporter: func(report web.ErrorReport) {
			reports = append(reports, report)
		},
	})

	tokenA, cookieA, _ := startSession(t, s)
	tokenB, cookieB, _ := startSession(t, s)
	if tokenA == tokenB {
		t.Fatal("different sessions produced the same token")
	}

	cases := []struct {
		name    string
		path    string
		cookies []*http.Cookie
		body    string
		headers map[string]string
	}{
		{"missing", "/submit", []*http.Cookie{cookieA}, "", nil},
		{"wrong header", "/submit", []*http.Cookie{cookieA}, "", map[string]string{csrf.HeaderName: "wrong"}},
		{"wrong form", "/form", []*http.Cookie{cookieA}, "_csrf=wrong&name=x", map[string]string{echo.HeaderContentType: echo.MIMEApplicationForm}},
		{"cross session", "/submit", []*http.Cookie{cookieB}, "", map[string]string{csrf.HeaderName: tokenA}},
		{"cookie only", "/submit", []*http.Cookie{cookieA, inboundCookie(csrf.DefaultXSRFCookieName, tokenA)}, "", nil},
		{"wrong xsrf header with valid cookie", "/submit", []*http.Cookie{cookieA, inboundCookie(csrf.DefaultXSRFCookieName, tokenA)}, "", map[string]string{csrf.XSRFHeaderName: "wrong"}},
		{"oversized wrong token", "/submit", []*http.Cookie{cookieA}, "", map[string]string{csrf.HeaderName: strings.Repeat("z", 4096)}},
		{"login without token", "/login", []*http.Cookie{cookieA}, "", nil},
		{"logout without token", "/logout", []*http.Cookie{cookieA}, "", nil},
		{"no session header", "/submit", nil, "", map[string]string{csrf.HeaderName: tokenA}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(s.server, http.MethodPost, tc.path, tc.cookies, tc.body, tc.headers)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
			}

			p := problem(t, rec)
			if p.Code != csrf.CodeInvalid || p.Kind != "forbidden" || p.Detail != "invalid or missing CSRF token" {
				t.Errorf("problem = code %q kind %q detail %q", p.Code, p.Kind, p.Detail)
			}

			body := rec.Body.String()
			for _, secret := range []string{tokenA, tokenB, cookieA.Value, cookieB.Value} {
				if strings.Contains(body, secret) {
					t.Errorf("problem body leaked %q: %s", secret, body)
				}
			}
		})
	}

	if len(reports) != len(cases) {
		t.Fatalf("reports = %d, want %d", len(reports), len(cases))
	}

	for _, report := range reports {
		rendered := report.Error.Error() + report.Problem.Detail
		for _, secret := range []string{tokenA, tokenB, cookieA.Value, cookieB.Value} {
			if strings.Contains(rendered, secret) {
				t.Errorf("report leaked %q: %s", secret, rendered)
			}
		}

		if strings.Contains(report.Problem.Detail, "wrong") {
			t.Errorf("report echoed submitted token: %q", report.Problem.Detail)
		}
	}

	// A failed logout must not destroy the session.
	still := do(s.server, http.MethodGet, "/token", []*http.Cookie{cookieA}, "", nil)
	if got := readToken(t, still).Token; got != tokenA {
		t.Errorf("token after failed logout = %q, want %q", got, tokenA)
	}
}

func TestCSRF_exemptsSafeMethodsBearerAndConfiguredRoutes(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{
		Exempt: func(c *echo.Context) bool {
			return c.Request().URL.Path == "/webhook"
		},
	}, web.Options{})

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace} {
		t.Run("safe "+method, func(t *testing.T) {
			rec := do(s.server, method, "/safe", nil, "", nil)
			if rec.Code == http.StatusForbidden {
				t.Errorf("%s /safe was CSRF rejected", method)
			}
		})
	}

	bearer := do(s.server, http.MethodPost, "/submit", nil, "", map[string]string{
		"Authorization": "Bearer api-token-123",
	})
	if bearer.Code != http.StatusOK {
		t.Errorf("bearer POST = %d %q, want 200 exempt", bearer.Code, bearer.Body.String())
	}

	token, sessionCookie, _ := startSession(t, s)
	bearerWithCookie := do(s.server, http.MethodPost, "/submit", []*http.Cookie{sessionCookie}, "", map[string]string{
		"Authorization": "Bearer api-token-123",
	})
	if bearerWithCookie.Code != http.StatusForbidden {
		t.Errorf("bearer POST with active session = %d, want 403 (no cookie-auth CSRF bypass)", bearerWithCookie.Code)
	}

	bearerWithCookieAndToken := do(s.server, http.MethodPost, "/submit", []*http.Cookie{sessionCookie}, "", map[string]string{
		"Authorization": "Bearer api-token-123",
		csrf.HeaderName: token,
	})
	if bearerWithCookieAndToken.Code != http.StatusOK {
		t.Errorf("bearer POST with active session and token = %d, want 200", bearerWithCookieAndToken.Code)
	}

	for _, header := range []string{"Bearer ", "Basic dXNlcjpwYXNz", "Bearer"} {
		rec := do(s.server, http.MethodPost, "/submit", nil, "", map[string]string{"Authorization": header})
		if rec.Code != http.StatusForbidden {
			t.Errorf("Authorization %q POST = %d, want 403", header, rec.Code)
		}
	}

	webhook := do(s.server, http.MethodPost, "/webhook", nil, "", nil)
	if webhook.Code != http.StatusOK {
		t.Errorf("exempt webhook POST = %d %q, want 200", webhook.Code, webhook.Body.String())
	}

	// A bearer header on a non-bearer route does not exempt it when the
	// application supplies its own bearer classifier.
	custom := newStack(t, session.CookieConfig{}, csrf.Options{
		IsBearer: func(c *echo.Context) bool {
			return strings.HasPrefix(c.Request().URL.Path, "/api/")
		},
	}, web.Options{})
	custom.server.Echo().POST("/api/submit", func(c *echo.Context) error {
		return c.String(http.StatusOK, "api")
	})

	if rec := do(custom.server, http.MethodPost, "/api/submit", nil, "", map[string]string{"Authorization": "Bearer x"}); rec.Code != http.StatusOK {
		t.Errorf("custom bearer route POST = %d, want 200", rec.Code)
	}

	if rec := do(custom.server, http.MethodPost, "/submit", nil, "", map[string]string{"Authorization": "Bearer x"}); rec.Code != http.StatusForbidden {
		t.Errorf("custom non-bearer route POST = %d, want 403", rec.Code)
	}
}

func TestCSRF_optionalXSRFCookieMirrorsTokenAndRequiresCanonicalHeader(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{XSRFCookie: true}, web.Options{})
	token, cookie, rec := startSession(t, s)

	xsrf := responseCookie(rec, csrf.DefaultXSRFCookieName)
	if xsrf == nil {
		t.Fatal("__Host-XSRF-TOKEN cookie not set")
	}

	if xsrf.Value != token || xsrf.Path != "/" || !xsrf.Secure || xsrf.HttpOnly || xsrf.SameSite != http.SameSiteLaxMode || xsrf.Domain != "" {
		t.Errorf("XSRF cookie attrs = %+v, want Secure Path=/ HttpOnly=false SameSite=Lax matching session", xsrf)
	}

	accepted := do(s.server, http.MethodPost, "/submit", []*http.Cookie{cookie}, "", map[string]string{
		csrf.XSRFHeaderName: token,
	})
	if accepted.Code != http.StatusOK {
		t.Errorf("X-XSRF-TOKEN POST = %d %q, want 200", accepted.Code, accepted.Body.String())
	}

	cookieOnly := do(s.server, http.MethodPost, "/submit", []*http.Cookie{cookie, inboundCookie(csrf.DefaultXSRFCookieName, token)}, "", nil)
	if cookieOnly.Code != http.StatusForbidden {
		t.Errorf("cookie-only POST = %d, want 403", cookieOnly.Code)
	}

	wrongHeader := do(s.server, http.MethodPost, "/submit", []*http.Cookie{cookie, inboundCookie(csrf.DefaultXSRFCookieName, token)}, "", map[string]string{
		csrf.XSRFHeaderName: "not-the-token",
	})
	if wrongHeader.Code != http.StatusForbidden {
		t.Errorf("wrong X-XSRF-TOKEN POST = %d, want 403", wrongHeader.Code)
	}

	noneCookie := session.DefaultCookieConfig()
	noneCookie.SameSite = session.SameSiteNone
	noneStack := newStack(t, noneCookie, csrf.Options{XSRFCookie: true}, web.Options{})
	_, _, noneRec := startSession(t, noneStack)
	noneXSRF := responseCookie(noneRec, csrf.DefaultXSRFCookieName)
	if noneXSRF == nil || noneXSRF.SameSite != http.SameSiteNoneMode || !noneXSRF.Secure {
		t.Errorf("SameSite=None XSRF cookie = %+v, want SameSite=None Secure", noneXSRF)
	}
}

func TestCSRF_rotatesOnSessionRegenerateAndClearsOnLogout(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{XSRFCookie: true}, web.Options{})
	token1, session1, _ := startSession(t, s)

	rotated := do(s.server, http.MethodPost, "/rotate", []*http.Cookie{session1}, "", map[string]string{
		csrf.HeaderName: token1,
	})
	if rotated.Code != http.StatusNoContent {
		t.Fatalf("POST /rotate = %d %s", rotated.Code, rotated.Body.String())
	}

	session2 := responseCookie(rotated, session.DefaultCookieName)
	if session2 == nil || session2.Value == session1.Value {
		t.Fatalf("rotated session cookie = %+v, want new ID", session2)
	}

	xsrf2 := responseCookie(rotated, csrf.DefaultXSRFCookieName)
	if xsrf2 == nil || xsrf2.Value == "" || xsrf2.Value == token1 {
		t.Fatalf("rotated XSRF cookie = %+v, want a new token", xsrf2)
	}

	token2 := xsrf2.Value

	oldTokenWithNewSession := do(s.server, http.MethodPost, "/submit", []*http.Cookie{session2}, "", map[string]string{
		csrf.HeaderName: token1,
	})
	if oldTokenWithNewSession.Code != http.StatusForbidden {
		t.Errorf("old token after rotate = %d, want 403", oldTokenWithNewSession.Code)
	}

	newTokenAccepted := do(s.server, http.MethodPost, "/submit", []*http.Cookie{session2}, "", map[string]string{
		csrf.HeaderName: token2,
	})
	if newTokenAccepted.Code != http.StatusOK {
		t.Errorf("new token after rotate = %d %q, want 200", newTokenAccepted.Code, newTokenAccepted.Body.String())
	}

	// Logout stays protected until a valid token is presented.
	rejectedLogout := do(s.server, http.MethodPost, "/logout", []*http.Cookie{session2}, "", nil)
	if rejectedLogout.Code != http.StatusForbidden {
		t.Fatalf("logout without token = %d, want 403", rejectedLogout.Code)
	}

	loggedOut := do(s.server, http.MethodPost, "/logout", []*http.Cookie{session2}, "", map[string]string{
		csrf.HeaderName: token2,
	})
	if loggedOut.Code != http.StatusNoContent {
		t.Fatalf("logout with token = %d %s", loggedOut.Code, loggedOut.Body.String())
	}

	if cleared := responseCookie(loggedOut, session.DefaultCookieName); cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("session cookie not expired on logout: %+v", cleared)
	}

	if cleared := responseCookie(loggedOut, csrf.DefaultXSRFCookieName); cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("XSRF cookie not expired on logout: %+v", cleared)
	}

	if _, err := s.manager.Load(context.Background(), session2.Value); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("session after logout = %v, want ErrNotFound", err)
	}

	fresh := do(s.server, http.MethodGet, "/token", []*http.Cookie{session2}, "", nil)
	if got := readToken(t, fresh).Token; got == token2 {
		t.Error("fresh session after logout reused the old token")
	}
}

func TestCSRF_rotationStaysConsistentWhenHandlerReturnsError(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{XSRFCookie: true}, web.Options{})
	token, cookie, _ := startSession(t, s)

	rec := do(s.server, http.MethodPost, "/rotate-error", []*http.Cookie{cookie}, "", map[string]string{
		csrf.HeaderName: token,
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("POST /rotate-error = %d, want 500: %s", rec.Code, rec.Body.String())
	}

	newSession := responseCookie(rec, session.DefaultCookieName)
	newXSRF := responseCookie(rec, csrf.DefaultXSRFCookieName)
	if newSession == nil || newSession.Value == cookie.Value {
		t.Fatalf("new session cookie = %+v, want rotated ID", newSession)
	}

	if newXSRF == nil || newXSRF.Value == "" || newXSRF.Value == token {
		t.Fatalf("new XSRF cookie = %+v, want rotated token persisted", newXSRF)
	}

	oldToken := do(s.server, http.MethodPost, "/submit", []*http.Cookie{newSession}, "", map[string]string{
		csrf.HeaderName: token,
	})
	if oldToken.Code != http.StatusForbidden {
		t.Errorf("old token after failed handler = %d, want 403", oldToken.Code)
	}

	newToken := do(s.server, http.MethodPost, "/submit", []*http.Cookie{newSession}, "", map[string]string{
		csrf.HeaderName: newXSRF.Value,
	})
	if newToken.Code != http.StatusOK {
		t.Errorf("new token after failed handler = %d, want 200", newToken.Code)
	}
}

func TestCSRF_expiresStaleXSRFCookieWhenNoSessionIsActive(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{XSRFCookie: true}, web.Options{})

	rec := do(s.server, http.MethodGet, "/safe", []*http.Cookie{
		inboundCookie(csrf.DefaultXSRFCookieName, "stale-token"),
	}, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /safe with stale XSRF cookie = %d: %s", rec.Code, rec.Body.String())
	}

	if expired := responseCookie(rec, csrf.DefaultXSRFCookieName); expired == nil || expired.MaxAge >= 0 {
		t.Errorf("stale XSRF cookie = %+v, want expired", expired)
	}

	clean := do(s.server, http.MethodGet, "/safe", nil, "", nil)
	if responseCookie(clean, csrf.DefaultXSRFCookieName) != nil {
		t.Error("request without XSRF cookie unexpectedly received one")
	}
}

func TestCSRF_explicitRotateAndClearHelpers(t *testing.T) {
	s := newStack(t, session.CookieConfig{}, csrf.Options{XSRFCookie: true}, web.Options{})
	token1, cookie, _ := startSession(t, s)

	rotated := do(s.server, http.MethodPost, "/rotate-explicit", []*http.Cookie{cookie}, "", map[string]string{
		csrf.HeaderName: token1,
	})
	if rotated.Code != http.StatusNoContent {
		t.Fatalf("POST /rotate-explicit = %d %s", rotated.Code, rotated.Body.String())
	}

	newSession := responseCookie(rotated, session.DefaultCookieName)
	newXSRF := responseCookie(rotated, csrf.DefaultXSRFCookieName)
	if newSession == nil || newXSRF == nil || newXSRF.Value == token1 {
		t.Fatalf("explicit rotate cookies = session %+v xsrf %+v", newSession, newXSRF)
	}

	cleared := do(s.server, http.MethodPost, "/clear", []*http.Cookie{newSession}, "", map[string]string{
		csrf.HeaderName: newXSRF.Value,
	})
	if cleared.Code != http.StatusNoContent {
		t.Fatalf("POST /clear = %d %s", cleared.Code, cleared.Body.String())
	}

	if expired := responseCookie(cleared, csrf.DefaultXSRFCookieName); expired == nil || expired.MaxAge >= 0 {
		t.Errorf("csrf.Clear did not expire XSRF cookie: %+v", expired)
	}

	afterClear := do(s.server, http.MethodPost, "/submit", []*http.Cookie{newSession}, "", map[string]string{
		csrf.HeaderName: newXSRF.Value,
	})
	if afterClear.Code != http.StatusForbidden {
		t.Errorf("token after csrf.Clear = %d, want 403", afterClear.Code)
	}
}

func TestCSRF_errorMappingSupports403And419WithoutTokenLeak(t *testing.T) {
	defaultMapping := csrf.ErrorMapping(0)
	if defaultMapping[csrf.CodeInvalid].Status != http.StatusForbidden {
		t.Errorf("default mapping = %+v, want 403", defaultMapping)
	}

	expiredMapping := csrf.ErrorMapping(419)
	if expiredMapping[csrf.CodeInvalid].Status != 419 || expiredMapping[csrf.CodeInvalid].Title != "Page Expired" {
		t.Errorf("419 mapping = %+v", expiredMapping)
	}

	s := newStack(t, session.CookieConfig{}, csrf.Options{}, web.Options{
		ErrorMapping: csrf.ErrorMapping(419),
	})
	token, cookie, _ := startSession(t, s)

	rec := do(s.server, http.MethodPost, "/submit", []*http.Cookie{cookie}, "", map[string]string{
		csrf.HeaderName: "wrong-" + token,
	})
	if rec.Code != 419 {
		t.Fatalf("mapped CSRF status = %d, want 419: %s", rec.Code, rec.Body.String())
	}

	p := problem(t, rec)
	if p.Code != csrf.CodeInvalid || p.Title != "Page Expired" {
		t.Errorf("mapped problem = code %q title %q", p.Code, p.Title)
	}

	if strings.Contains(rec.Body.String(), token) || strings.Contains(rec.Body.String(), "wrong-") {
		t.Errorf("mapped problem leaked submitted token: %s", rec.Body.String())
	}
}

func TestCSRF_failsClosedWithoutSessionMiddlewareAndRejectsBadOptions(t *testing.T) {
	csrfMW, err := csrf.New(csrf.Options{})
	if err != nil {
		t.Fatalf("csrf.New: %v", err)
	}

	srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true, HealthPath: "-", ReadyPath: "-"})
	srv.Echo().Use(csrfMW.Handler())
	srv.Echo().GET("/token", func(c *echo.Context) error {
		_, err := csrf.Token(c)

		return err
	})
	srv.Echo().POST("/submit", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	tokenRec := do(srv, http.MethodGet, "/token", nil, "", nil)
	if tokenRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /token without session middleware = %d, want 503", tokenRec.Code)
	}

	if p := problem(t, tokenRec); p.Code != "session.http.middleware_missing" {
		t.Errorf("problem code = %q, want session.http.middleware_missing", p.Code)
	}

	postRec := do(srv, http.MethodPost, "/submit", nil, "", nil)
	if postRec.Code != http.StatusForbidden {
		t.Fatalf("POST /submit without session middleware = %d, want 403", postRec.Code)
	}

	if _, err := csrf.New(csrf.Options{XSRFCookie: true, XSRFCookieName: "bad;name"}); !errors.Is(err, csrf.ErrInvalidConfig) {
		t.Errorf("bad XSRF cookie name error = %v, want csrf.ErrInvalidConfig", err)
	}
}
