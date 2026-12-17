package chromedp_test

import (
	"bytes"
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
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/webtest"
	"github.com/jordanbrauer/hex/webtest/browser"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
)

//go:embed testdata/pages/*.html
var pageFixtures embed.FS

func loadFixture(t testing.TB, name string) string {
	t.Helper()

	data, err := fs.ReadFile(pageFixtures, "testdata/pages/"+name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return string(data)
}

func writeFormResult(w http.ResponseWriter, heading string, form url.Values) {
	w.Header().Set("Content-Type", "text/html")

	_, _ = fmt.Fprintf(w, `<main class="notes-page"><p class="flash">%s</p>`, heading)

	for _, name := range []string{"title", "body", "csrf", "status", "notify", "pinned"} {
		_, _ = fmt.Fprintf(w, `<p class="field" data-name="%s">%s=%s</p>`,
			name, name, html.EscapeString(form.Get(name)))
	}

	_, _ = io.WriteString(w, `</main>`)
}

func newBrowserServer(t testing.TB) *httptest.Server {
	t.Helper()

	interactions := loadFixture(t, "interactions.html")
	notes := loadFixture(t, "notes.html")

	mux := http.NewServeMux()

	mux.HandleFunc("/interactions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, interactions)
	})

	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/interactions", http.StatusFound)
	})

	mux.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)

				return
			}

			writeFormResult(w, "Saved", r.PostForm)

			return
		}

		w.Header().Set("Content-Type", "text/html")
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

		writeFormResult(w, "Created", r.PostForm)
	})

	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<main class="notes-page"><p class="search">q=%s</p></main>`,
			html.EscapeString(r.URL.Query().Get("q")))
	})

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "abc123", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode}) //nolint:gosec // local HTTP test server; browser must send the session cookie
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<p class="login">signed in</p>`)
	})

	mux.HandleFunc("/whoami", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value != "abc123" {
			http.Error(w, "missing session", http.StatusUnauthorized)

			return
		}

		_, _ = fmt.Fprintf(w, `<p class="who">session=%s</p>`, html.EscapeString(cookie.Value))
	})

	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `<h1>Not found</h1>`)
	})

	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "session=response-secret; Path=/")
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `<html><body>`+strings.Repeat("padding-visible-page-", 2000)+`END_MARKER</body></html>`)
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return ts
}

func newDriverForTest(t *testing.T, baseURL string, options ...chromedp.Option) *chromedp.Driver {
	t.Helper()

	return newDriverForTB(t, t, baseURL, options...)
}

func newDriverForTB(t *testing.T, tb testing.TB, baseURL string, options ...chromedp.Option) *chromedp.Driver {
	t.Helper()

	opts := append([]chromedp.Option{chromedp.WithBaseURL(baseURL)}, options...)

	driver, err := chromedp.New(tb, opts...)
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

func TestNew_optionsAndErrors(t *testing.T) {
	t.Run("defaults are headless with a timeout", func(t *testing.T) {
		opts := chromedp.DefaultOptions()

		if !opts.Headless {
			t.Error("DefaultOptions().Headless = false, want true")
		}

		if opts.Timeout != 30*time.Second {
			t.Errorf("DefaultOptions().Timeout = %v, want 30s", opts.Timeout)
		}

		if opts.ExecutablePath != "" || opts.RemoteURL != "" {
			t.Errorf("default executable/remote = %q/%q, want empty", opts.ExecutablePath, opts.RemoteURL)
		}
	})

	t.Run("HEX_BROWSER_HEADED flips the default and explicit options override", func(t *testing.T) {
		t.Setenv("HEX_BROWSER_HEADED", "1")

		opts := chromedp.DefaultOptions()
		if opts.Headless {
			t.Error("HEX_BROWSER_HEADED=1 left Headless=true, want false")
		}

		chromedp.WithHeadless(true)(&opts)
		if !opts.Headless {
			t.Error("WithHeadless(true) did not override the environment default")
		}
	})

	t.Run("option funcs map every adapter setting", func(t *testing.T) {
		opts := chromedp.DefaultOptions()

		chromedp.WithBaseURL("http://example.test")(&opts)
		chromedp.WithHeadless(false)(&opts)
		chromedp.WithExecutablePath("/opt/chrome")(&opts)
		chromedp.WithRemoteURL("http://127.0.0.1:9222")(&opts)
		chromedp.WithTimeout(5 * time.Second)(&opts)
		chromedp.WithDebug(true)(&opts)

		if opts.BaseURL != "http://example.test" || opts.Headless || opts.ExecutablePath != "/opt/chrome" ||
			opts.RemoteURL != "http://127.0.0.1:9222" || opts.Timeout != 5*time.Second || !opts.Debug {
			t.Errorf("options = %+v, want every setter reflected", opts)
		}
	})

	t.Run("missing browser returns ErrBrowserUnavailable", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "no-such-browser")

		_, err := chromedp.New(t, chromedp.WithExecutablePath(missing))
		if !errors.Is(err, chromedp.ErrBrowserUnavailable) {
			t.Fatalf("New error = %v, want ErrBrowserUnavailable", err)
		}
	})

	t.Run("invalid base URL fails before launching", func(t *testing.T) {
		_, err := chromedp.New(t, chromedp.WithBaseURL("ftp://example.test"))
		if err == nil || !strings.Contains(err.Error(), "invalid base URL") {
			t.Fatalf("New error = %v, want invalid base URL", err)
		}
	})

	t.Run("unreachable remote URL reports attach failure", func(t *testing.T) {
		_, err := chromedp.New(t,
			chromedp.WithRemoteURL("http://127.0.0.1:1"),
			chromedp.WithTimeout(500*time.Millisecond))
		if err == nil || !strings.Contains(err.Error(), "attach remote browser") {
			t.Fatalf("New error = %v, want attach remote browser", err)
		}
	})
}

//nolint:gocognit,funlen,maintidx // end-to-end browser flows share one launched browser across subtests
func TestDriver_browserFlows(t *testing.T) {
	ts := newBrowserServer(t)
	driver := newDriverForTest(t, ts.URL+"/")

	t.Run("reports capabilities and options", func(t *testing.T) {
		caps := driver.Capabilities()

		for _, cap := range []browser.Capability{
			browser.CapabilityWaitFor,
			browser.CapabilityInteractions,
			browser.CapabilityJavaScript,
			browser.CapabilityDialogs,
			browser.CapabilityScreenshot,
			browser.CapabilityHTML,
		} {
			if !caps.Supports(cap) {
				t.Errorf("Capabilities().Supports(%q) = false, want true", cap)
			}
		}

		if got := len(caps.List()); got != 6 {
			t.Errorf("Capabilities().List() has %d entries, want 6", got)
		}

		opts := driver.Options()
		if opts.BaseURL != ts.URL || !opts.Headless || opts.Timeout != 30*time.Second {
			t.Errorf("Options() = %+v, want base %q headless 30s", opts, ts.URL)
		}
	})

	t.Run("navigates and asserts over the portable surface", func(t *testing.T) {
		driver.Visit("/interactions")

		if got := driver.Status(); got != http.StatusOK {
			t.Errorf("Status() = %d, want 200", got)
		}

		if got := driver.CurrentPath(); got != "/interactions" {
			t.Errorf("CurrentPath() = %q, want /interactions", got)
		}

		driver.AssertSee("Browser Fixture")
		driver.AssertNotSee("Not on the page")

		driver.Query(".user-card").Exists().Count(3).HasText("Bob").HasClass("active")
		driver.Query(".user-card").First().HasExactText("Alice")
		driver.Query(".user-card").Nth(1).HasExactText("Bob")
		driver.Query("h1").Text()
		driver.Query("#toggle").HasAttribute("data-clicks").HasAttributeValue("data-clicks", "0")
		driver.Query("#missing").DoesNotExist()
		driver.Query("#list").Find(".js-item").Count(1)

		if got := driver.Query("#toggle").Attr("data-clicks"); got != "0" {
			t.Errorf("Attr(data-clicks) = %q, want 0", got)
		}

		if got := driver.Query("h1").Text(); got != "Browser Fixture" {
			t.Errorf("Text() = %q, want Browser Fixture", got)
		}

		elemHTML, err := driver.QueryElement("h1").HTML()
		if err != nil {
			t.Fatalf("Element.HTML: %v", err)
		}

		if !strings.Contains(elemHTML, "<h1>Browser Fixture</h1>") {
			t.Errorf("Element.HTML = %q, want outer h1", elemHTML)
		}

		docHTML, err := driver.HTML()
		if err != nil {
			t.Fatalf("Driver.HTML: %v", err)
		}

		if !strings.Contains(docHTML, "Browser Fixture") || docHTML != driver.Body() {
			t.Error("Driver.HTML() and Body() should both expose rendered document HTML")
		}

		value, err := driver.Evaluate(`1 + 2`)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}

		if fmt.Sprint(value) != "3" {
			t.Errorf("Evaluate(1 + 2) = %#v, want 3", value)
		}

		png, err := driver.Screenshot()
		if err != nil {
			t.Fatalf("Screenshot: %v", err)
		}

		if !bytes.HasPrefix(png, []byte("\x89PNG\r\n\x1a\n")) {
			t.Errorf("Screenshot did not return PNG bytes: %.16q", png)
		}
	})

	t.Run("clicks, waits, and fills drive JavaScript", func(t *testing.T) {
		page := browser.NewPage(driver, "/interactions", "")
		page.Visit().Find("h1").HasText("Browser Fixture")

		if err := page.Find("#toggle").Click(); err != nil {
			t.Fatalf("Click element: %v", err)
		}

		page.Find("#toggle").HasAttributeValue("data-clicks", "1")
		page.Find("#panel").HasClass("open")

		if err := driver.Click("#toggle"); err != nil {
			t.Fatalf("Click: %v", err)
		}

		page.Find("#toggle").HasAttributeValue("data-clicks", "2")

		if err := driver.WaitFor(".delayed-visible"); err != nil {
			t.Fatalf("WaitFor: %v", err)
		}

		driver.Query(".delayed-visible").HasText("Ready after wait")

		if err := driver.Fill("#name", "Ada"); err != nil {
			t.Fatalf("Fill: %v", err)
		}

		driver.Query("#echo-name").HasText("Ada")

		if err := driver.QueryElement("#name").Fill("Grace"); err != nil {
			t.Fatalf("Element.Fill: %v", err)
		}

		driver.Query("#echo-name").HasText("Grace")

		if err := driver.Click("#add-js"); err != nil {
			t.Fatalf("Click: %v", err)
		}

		driver.Query(".js-item").Count(2).HasText("Added")
	})

	t.Run("forms and page objects share the portable vocabulary", func(t *testing.T) {
		page := webtest.NewPage(driver, "/notes", "main.notes-page")

		page.Visit().
			Fill("title", "From browser").
			Fill("body", "Browser body").
			SubmitForm("form.note-form").
			Find(".flash").HasText("Created")

		page.See("title=From browser").
			See("body=Browser body").
			See("csrf=token-123").
			See("status=published").
			See("notify=yes").
			NotSee("pinned=yes")

		page.Visit().
			Fill("q", "hex").
			SubmitForm("form.quick-form").
			Find(".search").HasText("q=hex")

		if got := driver.CurrentPath(); got != "/search?q=hex" {
			t.Errorf("CurrentPath() after form submit = %q, want /search?q=hex", got)
		}

		page.Visit().
			Fill("q", "default-method").
			SubmitForm("form.default-form").
			Find(".search").HasText("q=default-method")

		page.Visit().
			Fill("title", "Direct submit").
			Submit().
			Find(".flash").HasText("Saved")

		page.See("title=Direct submit")

		browserPage := browser.NewPage(driver, "/notes", "")
		browserPage.Visit()
		browserPage.Component("main.notes-page").Find("h1").HasText("Notes")
		browserPage.Find("p.secret").DoesNotExist()
	})

	t.Run("cookies, redirects, errors, and relative paths work", func(t *testing.T) {
		driver.Visit("/login")
		if got := driver.Status(); got != http.StatusOK {
			t.Errorf("login status = %d, want 200", got)
		}

		driver.Visit("/whoami")
		driver.AssertSee("session=abc123")

		driver.Visit("/missing")

		if got := driver.Status(); got != http.StatusNotFound {
			t.Errorf("Status() = %d, want 404", got)
		}

		driver.Visit("/redirect")
		driver.AssertSee("Browser Fixture")

		if got := driver.Status(); got != http.StatusOK {
			t.Errorf("redirect final status = %d, want 200", got)
		}

		driver.Visit("interactions")
		driver.AssertSee("Browser Fixture")

		driver.Visit("/search?q=direct")
		driver.AssertSee("q=direct")
	})
}

func TestDriver_failureDiagnosticsAreBounded(t *testing.T) {
	ts := newBrowserServer(t)
	tb := &captureTB{T: t}

	driver := newDriverForTB(t, tb, ts.URL)
	driver.Visit("/big")
	driver.Query(".missing").Exists()
	driver.AssertSee("NOT_PRESENT")

	captured := tb.messages()

	for _, want := range []string{
		"/big",
		"503",
		`".missing" not found in response`,
		`body missing "NOT_PRESENT"`,
		"truncated",
	} {
		if !strings.Contains(strings.Join(captured, "\n"), want) {
			t.Errorf("captured failure diagnostics missing %q:\n%s", want, strings.Join(captured, "\n"))
		}
	}

	dump := driver.Dump()

	for _, want := range []string{"/big", "503", "padding-visible-page-", "truncated"} {
		if !strings.Contains(dump, want) {
			t.Errorf("Dump() missing %q:\n%s", want, dump)
		}
	}

	for _, forbidden := range []string{"END_MARKER", "response-secret"} {
		if strings.Contains(dump, forbidden) {
			t.Errorf("Dump() leaked %q:\n%s", forbidden, dump)
		}
	}

	if len(dump) > 4096 {
		t.Errorf("Dump() length = %d, want <= 4096", len(dump))
	}

	output := strings.Join(tb.messages(), "\n")
	for _, forbidden := range []string{"END_MARKER", "response-secret"} {
		if strings.Contains(output, forbidden) {
			t.Errorf("failure output leaked %q:\n%s", forbidden, output)
		}
	}

	if len(output) > 20000 {
		t.Errorf("failure output length = %d, want bounded <= 20000", len(output))
	}
}

type captureTB struct {
	*testing.T

	mu   sync.Mutex
	msgs []string
}

func (c *captureTB) Errorf(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.msgs = append(c.msgs, fmt.Sprintf(format, args...))
}

func (c *captureTB) Helper() {}

func (c *captureTB) messages() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]string(nil), c.msgs...)
}

type sharedNotesPage struct {
	*webtest.Page
}

func newSharedNotesPage(driver webtest.Driver) *sharedNotesPage {
	return &sharedNotesPage{Page: webtest.NewPage(driver, "/notes", "main.notes-page")}
}

func (p *sharedNotesPage) Create(title, body string) *sharedNotesPage {
	p.Visit().Fill("title", title).Fill("body", body).SubmitForm("form.note-form")

	return p
}

func (p *sharedNotesPage) Cards() webtest.Element {
	return p.Find(".note-card")
}

func TestPageObject_targetsHTTPAndBrowserTiers(t *testing.T) {
	ts := newBrowserServer(t)

	t.Run("http", func(t *testing.T) {
		assertSharedNotesPage(t, "http", webtest.NewURL(t, ts.URL))
	})

	t.Run("browser", func(t *testing.T) {
		assertSharedNotesPage(t, "browser", newDriverForTest(t, ts.URL))
	})
}

func assertSharedNotesPage(t *testing.T, tier string, driver webtest.Driver) {
	t.Helper()

	page := newSharedNotesPage(driver)

	page.Visit()
	page.Find("h1").HasText("Notes")
	page.Cards().Count(2)
	page.Cards().First().HasClass("active")

	title := "From " + tier
	page.Create(title, "Shared body").
		Find(".flash").HasText("Created")

	page.See("title=" + title).
		See("body=Shared body").
		See("csrf=token-123").
		See("status=published").
		NotSee("pinned=yes")

	if got := driver.CurrentPath(); got != "/notes/create" {
		t.Errorf("CurrentPath() after form submit = %q, want /notes/create", got)
	}
}
