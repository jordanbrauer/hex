package provider_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/file"
	"github.com/jordanbrauer/hex/session/http"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
	"github.com/jordanbrauer/hex/view/provider"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/csrf"
)

type csrfStack struct {
	server    *web.Server
	manager   *session.Manager
	sessionMW *sessionhttp.Middleware
}

func newCSRFStack(t *testing.T, withSecurity bool) *csrfStack {
	t.Helper()

	cookieCfg := session.DefaultCookieConfig()
	cookieCfg.Secure = false

	stack := &csrfStack{}

	if withSecurity {
		store, err := file.New(file.Options{Dir: filepath.Join(t.TempDir(), "sessions")})
		if err != nil {
			t.Fatalf("session file store: %v", err)
		}

		manager, err := session.New(store, session.Options{})
		if err != nil {
			t.Fatalf("session.New: %v", err)
		}

		sessionMW, err := sessionhttp.New(sessionhttp.Options{Manager: manager, Cookie: cookieCfg})
		if err != nil {
			t.Fatalf("sessionhttp.New: %v", err)
		}

		csrfMW, err := csrf.New(csrf.Options{XSRFCookie: true})
		if err != nil {
			t.Fatalf("csrf.New: %v", err)
		}

		stack.manager = manager
		stack.sessionMW = sessionMW

		srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true, HealthPath: "-", ReadyPath: "-"})
		srv.Echo().Use(sessionMW.Handler(), csrfMW.Handler())
		srv.Echo().POST("/submit", func(c *echo.Context) error { return c.String(http.StatusOK, "submitted") })
		stack.server = srv
	} else {
		srv := web.New(web.Options{DisableLogger: true, DisableRequestID: true, HealthPath: "-", ReadyPath: "-"})
		stack.server = srv
	}

	kernel := hex.New()
	kernel.Singleton("http", func(*container.Container) (any, error) { return stack.server, nil })

	fsys := sub(t, "csrf")
	compiler := jade.New(fsys)
	p := &provider.Provider{
		FS: fsys,
		Options: []view.Option{
			view.WithExtension(".gotmpl"),
			view.WithPreprocessor(".pug", compiler.Preprocess),
			view.WithPreprocessor(".jade", compiler.Preprocess),
		},
	}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("register view provider: %v", err)
	}

	for _, name := range []string{"gotmpl/home", "pug/home"} {
		name := name
		stack.server.Echo().GET("/"+name, func(c *echo.Context) error {
			return c.Render(http.StatusOK, name, nil)
		})
	}

	return stack
}

func (s *csrfStack) do(t *testing.T, method, path, body string, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}

	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	for name, value := range headers {
		req.Header.Set(name, value)
	}

	rec := httptest.NewRecorder()
	s.server.Echo().ServeHTTP(rec, req)

	return rec
}

func responseCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

func attrValue(t *testing.T, body, attr string) string {
	t.Helper()

	marker := attr
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("body missing %s:\n%s", attr, body)
	}

	start += len(marker)
	end := strings.IndexByte(body[start:], '"')
	if end < 0 {
		t.Fatalf("unterminated %s in body:\n%s", attr, body)
	}

	return body[start : start+end]
}

func metaToken(t *testing.T, body string) string {
	t.Helper()

	return attrValue(t, body, `name="csrf-token" content="`)
}

func fieldToken(t *testing.T, body string) string {
	t.Helper()

	return attrValue(t, body, `name="_csrf" value="`)
}

//nolint:gocognit // end-to-end HTTP matrix covering rendering, token acceptance, rejection, and exemptions.
func TestProvider_csrfHelpersRenderRealTokensForGotmplAndPug(t *testing.T) {
	stack := newCSRFStack(t, true)

	for _, name := range []string{"gotmpl/home", "pug/home"} {
		t.Run(name, func(t *testing.T) {
			rec := stack.do(t, http.MethodGet, "/"+name, "", nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /%s = %d: %s", name, rec.Code, rec.Body.String())
			}

			body := rec.Body.String()
			token := metaToken(t, body)
			if len(token) != 43 {
				t.Fatalf("meta token length = %d, want 43: %q", len(token), token)
			}

			if field := fieldToken(t, body); field != token {
				t.Errorf("field token = %q, want meta token %q", field, token)
			}

			if !strings.Contains(body, `<input type="hidden" name="_csrf" value="`+token+`">`) {
				t.Errorf("rendered hidden csrf field missing:\n%s", body)
			}

			sessionCookie := responseCookie(rec, stack.sessionMW.Options().Cookie.Name)
			if sessionCookie == nil || sessionCookie.Value == "" {
				t.Fatal("rendering csrfToken did not set a session cookie")
			}

			xsrf := responseCookie(rec, csrf.DefaultXSRFCookieName)
			if xsrf == nil || xsrf.Value != token {
				t.Errorf("XSRF cookie = %+v, want value %q", xsrf, token)
			}

			if xsrf != nil && (xsrf.HttpOnly || !xsrf.Secure || xsrf.Path != "/") {
				t.Errorf("XSRF cookie attributes = %+v, want JS-readable Secure Path=/", xsrf)
			}

			cookies := []*http.Cookie{sessionCookie}

			valid := stack.do(t, http.MethodPost, "/submit", "", cookies, map[string]string{csrf.HeaderName: token})
			if valid.Code != http.StatusOK || valid.Body.String() != "submitted" {
				t.Errorf("POST with valid token = %d %q, want 200 submitted", valid.Code, valid.Body.String())
			}

			xsrfValid := stack.do(t, http.MethodPost, "/submit", "", cookies, map[string]string{csrf.XSRFHeaderName: token})
			if xsrfValid.Code != http.StatusOK {
				t.Errorf("POST with valid X-XSRF-TOKEN = %d, want 200", xsrfValid.Code)
			}

			formValid := stack.do(t, http.MethodPost, "/submit", "_csrf="+token, cookies, map[string]string{
				echo.HeaderContentType: echo.MIMEApplicationForm,
			})
			if formValid.Code != http.StatusOK {
				t.Errorf("POST with hidden form token = %d, want 200", formValid.Code)
			}

			missing := stack.do(t, http.MethodPost, "/submit", "", cookies, nil)
			if missing.Code != http.StatusForbidden || !strings.Contains(missing.Body.String(), `"code":"csrf.invalid"`) {
				t.Errorf("POST missing token = %d %s, want 403 csrf.invalid", missing.Code, missing.Body.String())
			}

			wrong := stack.do(t, http.MethodPost, "/submit", "", cookies, map[string]string{csrf.HeaderName: "wrong"})
			if wrong.Code != http.StatusForbidden || !strings.Contains(wrong.Body.String(), `"code":"csrf.invalid"`) {
				t.Errorf("POST wrong token = %d %s, want 403 csrf.invalid", wrong.Code, wrong.Body.String())
			}

			if strings.Contains(missing.Body.String(), token) || strings.Contains(wrong.Body.String(), token) {
				t.Error("csrf.invalid response leaked the canonical token")
			}

			bearer := stack.do(t, http.MethodPost, "/submit", "", nil, map[string]string{"Authorization": "Bearer api-token"})
			if bearer.Code != http.StatusOK {
				t.Errorf("bearer POST without session = %d, want 200 (exempt)", bearer.Code)
			}
		})
	}
}

func TestProvider_csrfHelpersAreInertWithoutSessionMiddleware(t *testing.T) {
	stack := newCSRFStack(t, false)

	for _, name := range []string{"gotmpl/home", "pug/home"} {
		t.Run(name, func(t *testing.T) {
			rec := stack.do(t, http.MethodGet, "/"+name, "", nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /%s = %d: %s", name, rec.Code, rec.Body.String())
			}

			body := rec.Body.String()
			if token := metaToken(t, body); token != "" {
				t.Errorf("inert meta token = %q, want empty", token)
			}

			if strings.Contains(body, "_csrf") {
				t.Errorf("inert csrfField rendered markup:\n%s", body)
			}

			if len(rec.Result().Cookies()) != 0 {
				t.Errorf("inert render set cookies: %v", rec.Result().Cookies())
			}
		})
	}
}

func TestProvider_csrfFieldEscapesSessionTokenInMarkup(t *testing.T) {
	stack := newCSRFStack(t, true)
	ctx := context.Background()

	sess, err := stack.manager.Create(ctx)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	malicious := `"><script>alert('x')</script>`
	if err := sess.Set(csrf.SessionKey, malicious); err != nil {
		t.Fatalf("set token: %v", err)
	}

	if err := stack.manager.Save(ctx, sess); err != nil {
		t.Fatalf("save session: %v", err)
	}

	cookie := &http.Cookie{Name: stack.sessionMW.Options().Cookie.Name, Value: sess.ID()} //nolint:gosec // G124: test request cookie mirrors the session middleware config.
	for _, name := range []string{"gotmpl/home", "pug/home"} {
		t.Run(name, func(t *testing.T) {
			rec := stack.do(t, http.MethodGet, "/"+name, "", []*http.Cookie{cookie}, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /%s = %d: %s", name, rec.Code, rec.Body.String())
			}

			body := rec.Body.String()
			if strings.Contains(body, "<script>") {
				t.Errorf("rendered HTML contains unescaped script tag:\n%s", body)
			}

			if !strings.Contains(body, `value="&#34;&gt;&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;"`) {
				t.Errorf("hidden field did not HTML-escape the token:\n%s", body)
			}
		})
	}
}
