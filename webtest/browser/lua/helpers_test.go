package lua_test

import (
	"embed"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
)

//go:embed testdata/acceptance
var acceptanceFS embed.FS

//go:embed testdata/pages/*.html
var pageFixtures embed.FS

func loadPage(t testing.TB, name string) string {
	t.Helper()

	data, err := fs.ReadFile(pageFixtures, "testdata/pages/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return string(data)
}

func newTierServer(t testing.TB) *httptest.Server {
	t.Helper()

	notes := loadPage(t, "notes.html")
	interactions := loadPage(t, "interactions.html")

	renderResult := func(w http.ResponseWriter, form url.Values) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		title := html.EscapeString(form.Get("title"))

		_, _ = fmt.Fprintf(w, `<main class="notes-page"><h1>Notes</h1><p class="flash">Created</p>`+
			`<ul class="notes-list">`+
			`<li class="note-card active"><a href="/notes/1">Write the guide</a></li>`+
			`<li class="note-card"><a href="/notes/2">Ship it</a></li>`+
			`<li class="note-card"><a href="/notes/3">%s</a></li></ul>`+
			`<p class="field">title=%s</p><p class="field">body=%s</p>`+
			`<p class="field">csrf=%s</p><p class="field">status=%s</p>`+
			`<p class="field">notify=%s</p><p class="field">pinned=%s</p></main>`,
			title,
			title,
			html.EscapeString(form.Get("body")),
			html.EscapeString(form.Get("csrf")),
			html.EscapeString(form.Get("status")),
			html.EscapeString(form.Get("notify")),
			html.EscapeString(form.Get("pinned")))
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)

				return
			}

			renderResult(w, r.PostForm)

			return
		}

		_, _ = io.WriteString(w, notes)
	})

	mux.HandleFunc("/notes/create", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)

			return
		}

		renderResult(w, r.PostForm)
	})

	mux.HandleFunc("/interactions", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, interactions)
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return ts
}

// openBrowser returns a chromedp driver or skips cleanly when no installed
// Chrome-family browser is available. CI sets HEX_REQUIRE_BROWSER=1 to fail
// loudly instead.
func openBrowser(t *testing.T, options ...chromedp.Option) *chromedp.Driver {
	t.Helper()

	driver, err := chromedp.New(t, options...)
	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
		if os.Getenv("HEX_REQUIRE_BROWSER") == "1" {
			t.Fatalf("browser required but unavailable: %v", err)
		}

		t.Skipf("browser unavailable: %v", err)
	}

	if err != nil {
		t.Fatalf("start browser: %v", err)
	}

	return driver
}

func newRealBrowser(t *testing.T, baseURL string) *chromedp.Driver {
	t.Helper()

	return openBrowser(t, chromedp.WithBaseURL(baseURL))
}

func newLuaEnv(t testing.TB, module *hexlua.Module) *hexlua.Environment {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := module.Install(env); err != nil {
		t.Fatalf("install Lua module: %v", err)
	}

	return env
}

func execScript(t testing.TB, env *hexlua.Environment, script string) {
	t.Helper()

	if err := env.ExecString(script, "browser_lua_test.lua"); err != nil {
		t.Fatalf("exec Lua script: %v", err)
	}
}

// fakeBrowserDriver implements browser.Driver plus io.Closer for black-box
// capability, diagnostic, and cleanup tests without launching a browser.
type fakeBrowserDriver struct {
	caps browser.Capabilities

	path   string
	status int
	body   string
	dump   string

	waitErr   error
	clickErr  error
	fillErr   error
	evalErr   error
	dialogErr error
	shotErr   error
	htmlErr   error

	evalResult any
	screenshot []byte
	html       string

	ops        []string
	closeCalls int
	closeErr   error
}

var (
	_ browser.Driver = (*fakeBrowserDriver)(nil)
	_ io.Closer      = (*fakeBrowserDriver)(nil)
)

func newFakeBrowser(caps browser.Capabilities) *fakeBrowserDriver {
	return &fakeBrowserDriver{
		caps:       caps,
		status:     http.StatusOK,
		evalResult: 3,
		screenshot: []byte("\x89PNG\r\n\x1a\nfake"),
		html:       "<html><body>fake</body></html>",
		dump:       "last browser page: /interactions -> 200\nbody:\n<html></html>",
	}
}

func allCapabilities() browser.Capabilities {
	return browser.Capabilities{
		WaitFor:      true,
		Interactions: true,
		JavaScript:   true,
		Dialogs:      true,
		Screenshot:   true,
		HTML:         true,
	}
}

func (d *fakeBrowserDriver) record(op string) {
	d.ops = append(d.ops, op)
}

func (d *fakeBrowserDriver) Visit(path string) {
	d.record("visit " + path)
	d.path = path
}

func (d *fakeBrowserDriver) CurrentPath() string { return d.path }
func (d *fakeBrowserDriver) Status() int         { return d.status }
func (d *fakeBrowserDriver) Body() string        { return d.body }

func (d *fakeBrowserDriver) Query(selector string) webtest.Element {
	return d.QueryElement(selector)
}

func (d *fakeBrowserDriver) QueryElement(selector string) browser.Element {
	return &fakeBrowserElement{driver: d, selector: selector}
}

func (d *fakeBrowserDriver) AssertSee(string)              {}
func (d *fakeBrowserDriver) AssertNotSee(string)           {}
func (d *fakeBrowserDriver) SubmitForm(string, url.Values) {}

func (d *fakeBrowserDriver) Capabilities() browser.Capabilities { return d.caps }
func (d *fakeBrowserDriver) Options() browser.Options           { return browser.DefaultOptions() }
func (d *fakeBrowserDriver) Dump() string                       { return d.dump }

func (d *fakeBrowserDriver) WaitFor(selector string) error {
	d.record("wait_for " + selector)

	return d.waitErr
}

func (d *fakeBrowserDriver) Click(selector string) error {
	d.record("click " + selector)

	return d.clickErr
}

func (d *fakeBrowserDriver) Fill(selector, value string) error {
	d.record("fill " + selector + "=" + value)

	return d.fillErr
}

func (d *fakeBrowserDriver) Evaluate(script string) (any, error) {
	d.record("evaluate " + script)
	if d.evalErr != nil {
		return nil, d.evalErr
	}

	return d.evalResult, nil
}

func (d *fakeBrowserDriver) HandleDialog(accept bool) error {
	if accept {
		d.record("handle_dialog true")
	} else {
		d.record("handle_dialog false")
	}

	return d.dialogErr
}

func (d *fakeBrowserDriver) Screenshot() ([]byte, error) {
	d.record("screenshot")
	if d.shotErr != nil {
		return nil, d.shotErr
	}

	return append([]byte(nil), d.screenshot...), nil
}

func (d *fakeBrowserDriver) HTML() (string, error) {
	d.record("html")
	if d.htmlErr != nil {
		return "", d.htmlErr
	}

	return d.html, nil
}

func (d *fakeBrowserDriver) Close() error {
	d.closeCalls++

	return d.closeErr
}

type fakeBrowserElement struct {
	driver   *fakeBrowserDriver
	selector string
}

var (
	_ webtest.Element = (*fakeBrowserElement)(nil)
	_ browser.Element = (*fakeBrowserElement)(nil)
)

func (e *fakeBrowserElement) Exists() webtest.Element             { return e }
func (e *fakeBrowserElement) DoesNotExist() webtest.Element       { return e }
func (e *fakeBrowserElement) Count(int) webtest.Element           { return e }
func (e *fakeBrowserElement) HasText(string) webtest.Element      { return e }
func (e *fakeBrowserElement) HasExactText(string) webtest.Element { return e }
func (e *fakeBrowserElement) HasClass(string) webtest.Element     { return e }
func (e *fakeBrowserElement) HasAttribute(string) webtest.Element { return e }
func (e *fakeBrowserElement) HasAttributeValue(string, string) webtest.Element {
	return e
}
func (e *fakeBrowserElement) Attr(string) string          { return "attr" }
func (e *fakeBrowserElement) Text() string                { return "text" }
func (e *fakeBrowserElement) Find(string) webtest.Element { return e }
func (e *fakeBrowserElement) First() webtest.Element      { return e }
func (e *fakeBrowserElement) Nth(int) webtest.Element     { return e }

func (e *fakeBrowserElement) WaitFor() error {
	e.driver.record("element wait_for " + e.selector)

	return e.driver.waitErr
}

func (e *fakeBrowserElement) Click() error {
	e.driver.record("element click " + e.selector)

	return e.driver.clickErr
}

func (e *fakeBrowserElement) Fill(value string) error {
	e.driver.record("element fill " + e.selector + "=" + value)

	return e.driver.fillErr
}

func (e *fakeBrowserElement) HTML() (string, error) {
	e.driver.record("element html " + e.selector)
	if e.driver.htmlErr != nil {
		return "", e.driver.htmlErr
	}

	return e.driver.html, nil
}
