package app_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/web/csrf"
)

func csrfAttr(t *testing.T, body, marker string) string {
	t.Helper()

	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("body missing %s:\n%s", marker, body)
	}

	start += len(marker)

	end := strings.IndexByte(body[start:], '"')
	if end < 0 {
		t.Fatalf("unterminated %s in body:\n%s", marker, body)
	}

	return body[start : start+end]
}

func TestGeneratedFrontendCSRF_renderedFormsLoginLogoutAndRotation(t *testing.T) {
	stack := bootStack(t)

	if stack.services.Config.Guard != "session" {
		t.Skipf("session-only test; guard=%s", stack.services.Config.Guard)
	}

	home := stack.request(http.MethodGet, "/", "", nil)
	if home.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200: %s", home.Code, home.Body.String())
	}

	body := home.Body.String()
	token := csrfAttr(t, body, `name="csrf-token" content="`)
	if len(token) != 43 {
		t.Fatalf("rendered CSRF token length = %d, want 43: %q", len(token), token)
	}

	if got := strings.Count(body, `<input type="hidden" name="_csrf" value="`+token+`">`); got != 2 {
		t.Errorf("rendered home hidden _csrf fields = %d, want 2 (login + logout):\n%s", got, body)
	}

	for _, want := range []string{`action="/login"`, `action="/logout"`, `name="identifier"`, `name="password"`} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered home missing %q:\n%s", want, body)
		}
	}

	sessionCookie := sessionCookieFor(home, session.DefaultCookieName)
	if sessionCookie == "" {
		t.Fatal("GET / did not set a session cookie")
	}

	if xsrf := sessionCookieFor(home, csrf.DefaultXSRFCookieName); xsrf != token {
		t.Errorf("XSRF cookie = %q, want canonical token %q", xsrf, token)
	}

	// Runtime tokens stay out of generated static assets/template sources.
	for _, pattern := range []string{
		filepath.Join("web", "resources", "js", "csrf.*"),
		filepath.Join("web", "views", "layouts", "main.*"),
	} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}

		for _, match := range matches {
			source, err := os.ReadFile(match)
			if err != nil {
				t.Fatalf("read %s: %v", match, err)
			}

			if strings.Contains(string(source), token) {
				t.Errorf("static source %s embedded the runtime CSRF token", match)
			}
		}
	}

	// Mutating routes reject missing tokens with the canonical csrf.invalid
	// error before any credential/session work.
	missing := stack.request(http.MethodPost, "/login", "identifier=alice%40example.com&password=secret123",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
		&http.Cookie{Name: session.DefaultCookieName, Value: sessionCookie})
	if missing.Code != http.StatusForbidden {
		t.Fatalf("POST /login without CSRF = %d, want 403: %s", missing.Code, missing.Body.String())
	}

	if !strings.Contains(missing.Body.String(), `"code":"csrf.invalid"`) {
		t.Errorf("missing-token response = %s, want csrf.invalid", missing.Body.String())
	}

	if strings.Contains(missing.Body.String(), token) {
		t.Error("csrf.invalid response leaked the canonical token")
	}

	wrong := stack.request(http.MethodPost, "/logout", "", map[string]string{csrf.HeaderName: "wrong"},
		&http.Cookie{Name: session.DefaultCookieName, Value: sessionCookie})
	if wrong.Code != http.StatusForbidden || !strings.Contains(wrong.Body.String(), `"code":"csrf.invalid"`) {
		t.Errorf("POST /logout with wrong CSRF = %d %s, want 403 csrf.invalid", wrong.Code, wrong.Body.String())
	}

	form := "identifier=alice%40example.com&password=secret123&_csrf=" + token
	login := stack.request(http.MethodPost, "/login", form,
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
		&http.Cookie{Name: session.DefaultCookieName, Value: sessionCookie})
	if login.Code != http.StatusOK {
		t.Fatalf("POST /login with rendered token = %d, want 200: %s", login.Code, login.Body.String())
	}

	rotatedSession := sessionCookieFor(login, session.DefaultCookieName)
	if rotatedSession == "" || rotatedSession == sessionCookie {
		t.Fatalf("login session cookie = %q, want rotated from %q", rotatedSession, sessionCookie)
	}

	rotatedCookie := &http.Cookie{Name: session.DefaultCookieName, Value: rotatedSession}

	afterLogin := stack.request(http.MethodGet, "/", "", nil, rotatedCookie)
	if afterLogin.Code != http.StatusOK {
		t.Fatalf("GET / after login = %d: %s", afterLogin.Code, afterLogin.Body.String())
	}

	rotatedToken := csrfAttr(t, afterLogin.Body.String(), `name="csrf-token" content="`)
	if rotatedToken == "" || rotatedToken == token {
		t.Fatalf("CSRF token after login = %q, want rotation from %q", rotatedToken, token)
	}

	if xsrf := sessionCookieFor(afterLogin, csrf.DefaultXSRFCookieName); xsrf != rotatedToken {
		t.Errorf("XSRF cookie after login = %q, want %q", xsrf, rotatedToken)
	}

	// The pre-login token must no longer be accepted.
	stale := stack.request(http.MethodPost, "/logout", "_csrf="+token,
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, rotatedCookie)
	if stale.Code != http.StatusForbidden || !strings.Contains(stale.Body.String(), `"code":"csrf.invalid"`) {
		t.Errorf("POST /logout with pre-login token = %d %s, want 403 csrf.invalid", stale.Code, stale.Body.String())
	}

	// The XSRF cookie mirrors the canonical token and works via X-XSRF-TOKEN.
	me := stack.request(http.MethodGet, "/me", "", nil, rotatedCookie)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /me after login = %d: %s", me.Code, me.Body.String())
	}

	logout := stack.request(http.MethodPost, "/logout", "", map[string]string{
		csrf.XSRFHeaderName: rotatedToken,
	}, rotatedCookie)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("POST /logout with rotated X-XSRF-TOKEN = %d, want 204: %s", logout.Code, logout.Body.String())
	}

	if rec := stack.request(http.MethodGet, "/me", "", nil, rotatedCookie); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /me after logout = %d, want 401", rec.Code)
	}
}
