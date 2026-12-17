package lua_test

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/webtest"
)

//go:embed testdata/site/*.html
var siteFS embed.FS

func readSiteFile(t testing.TB, name string) string {
	t.Helper()

	data, err := fs.ReadFile(siteFS, "testdata/site/"+name)
	if err != nil {
		t.Fatalf("read site fixture %s: %v", name, err)
	}

	return string(data)
}

func writeSiteHTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

type formResult struct {
	Name        string
	Description string
	CSRF        string
	Status      string
	Notify      string
	Pinned      string
	Disabled    string
}

// newWidgetsServer starts the HTTP tier fixture shared by the direct Lua module
// and bdd/lua integration tests. /widgets requires both the session cookie set
// by /login and an X-Token request header, proving the Lua module drives the
// same stateful webtest.Client across calls.
func newWidgetsServer(t testing.TB) *httptest.Server {
	t.Helper()

	widgetsHTML := readSiteFile(t, "widgets.html")
	loginHTML := readSiteFile(t, "login.html")
	unauthorizedHTML := readSiteFile(t, "unauthorized.html")
	resultTemplate := template.Must(template.ParseFS(siteFS, "testdata/site/result.html"))

	authorized := func(w http.ResponseWriter, r *http.Request) bool {
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value != "ok" || r.Header.Get("X-Token") == "" {
			writeSiteHTML(w, http.StatusUnauthorized, unauthorizedHTML)

			return false
		}

		return true
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, _ *http.Request) {
		//nolint:gosec // G124: httptest server is plain HTTP; a Secure cookie would not round-trip.
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
		writeSiteHTML(w, http.StatusOK, loginHTML)
	})
	mux.HandleFunc("/widgets", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		if r.Method != http.MethodPost {
			writeSiteHTML(w, http.StatusOK, widgetsHTML)

			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)

			return
		}

		var body bytes.Buffer
		if err := resultTemplate.Execute(&body, formResult{
			Name:        r.PostForm.Get("name"),
			Description: r.PostForm.Get("description"),
			CSRF:        r.PostForm.Get("csrf"),
			Status:      r.PostForm.Get("status"),
			Notify:      r.PostForm.Get("notify"),
			Pinned:      r.PostForm.Get("pinned"),
			Disabled:    r.PostForm.Get("disabled-field"),
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)

			return
		}

		writeSiteHTML(w, http.StatusOK, body.String())
	})
	mux.HandleFunc("/whoami", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		cookie, _ := r.Cookie("session")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "token=%s cookie=%s", r.Header.Get("X-Token"), cookie.Value) //nolint:gosec // G705: test-only text/plain echo of a test-controlled header and cookie.
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return ts
}

// testWebProvider binds a minimal *web.Server under "http" so tests can build
// an in-process webtest.New(t, app) client.
type testWebProvider struct {
	provider.Base

	body string
}

func (p *testWebProvider) Register(app provider.Application) error {
	srv := web.New(web.Options{Address: ":0"})
	srv.Echo().GET("/inprocess", func(c *echo.Context) error {
		return c.HTML(http.StatusOK, p.body)
	})

	app.Singleton("http", func(*container.Container) (any, error) {
		return srv, nil
	})

	return nil
}

// captureT captures testing.TB failures so assertion diagnostics can be
// inspected without failing the enclosing test.
type captureT struct {
	testing.TB

	fatal    bool
	fatalMsg string
	errors   []string
	cleanups []func()
}

func (c *captureT) Helper() {}

func (c *captureT) Cleanup(fn func()) {
	c.cleanups = append(c.cleanups, fn)
}

func (c *captureT) cleanup() {
	for i := len(c.cleanups) - 1; i >= 0; i-- {
		c.cleanups[i]()
	}
}

func (c *captureT) Fatalf(format string, args ...any) {
	c.fatal = true
	c.fatalMsg = fmt.Sprintf(format, args...)
}

func (c *captureT) Errorf(format string, args ...any) {
	c.errors = append(c.errors, fmt.Sprintf(format, args...))
}

func (c *captureT) Fail()               {}
func (c *captureT) FailNow()            {}
func (c *captureT) Log(...any)          {}
func (c *captureT) Logf(string, ...any) {}
func (c *captureT) Parallel()           {}

func (c *captureT) Run(string, func(*testing.T)) bool { return true }

func newInProcessClient(t *testing.T) *webtest.Client {
	t.Helper()

	app := hextest.NewApp(t, &testWebProvider{body: readSiteFile(t, "login.html")})

	return webtest.New(t, app)
}
