package browser_test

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
	"os/exec"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/bdd"
	"github.com/jordanbrauer/hex/webtest"
	browserbdd "github.com/jordanbrauer/hex/webtest/bdd/browser"
	"github.com/jordanbrauer/hex/webtest/browser"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
)

//go:embed testdata/features/*.feature
var features embed.FS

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

func newBDDServer(t testing.TB) *httptest.Server {
	t.Helper()

	interactions := loadFixture(t, "interactions.html")
	notes := loadFixture(t, "notes.html")

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, interactions)
	})

	mux.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)

				return
			}

			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprintf(w,
				`<main class="notes-page"><p class="flash">Created</p><p>title=%s</p><p>body=%s</p><p>csrf=%s</p></main>`,
				html.EscapeString(r.PostForm.Get("title")),
				html.EscapeString(r.PostForm.Get("body")),
				html.EscapeString(r.PostForm.Get("csrf")))

			return
		}

		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, notes)
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return ts
}

func TestBrowserBDD_endToEnd(t *testing.T) {
	ts := newBDDServer(t)

	driver, err := chromedp.New(t, chromedp.WithBaseURL(ts.URL))
	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
		if os.Getenv("HEX_REQUIRE_BROWSER") == "1" {
			t.Fatalf("browser required but unavailable: %v", err)
		}

		t.Skipf("browser unavailable: %v", err)
	}

	if err != nil {
		t.Fatalf("start browser: %v", err)
	}

	suite := bdd.NewSuiteFS(t, features, "testdata/features/browser.feature")
	browserbdd.Register(suite, func() browser.Driver { return driver })
	suite.Run()
}

func TestBrowserBDD_capabilityUnsupportedSkipsClearly(t *testing.T) {
	//nolint:gosec // os.Args[0] is the test binary itself, not untrusted input.
	cmd := exec.Command(os.Args[0], "-test.run=^TestBrowserBDD_capabilitySkipHelper$", "-test.v")
	cmd.Env = append(os.Environ(), "HEXTEST_BDD_CAPABILITY_SKIP=1")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("skip helper failed: %v\n%s", err, out)
	}

	output := string(out)
	for _, want := range []string{"unsupported capability", "interactions"} {
		if !strings.Contains(output, want) {
			t.Errorf("skip output missing %q:\n%s", want, output)
		}
	}

	if !strings.Contains(output, "SKIP") {
		t.Errorf("skip output missing SKIP marker:\n%s", output)
	}
}

func TestBrowserBDD_capabilitySkipHelper(t *testing.T) {
	if os.Getenv("HEXTEST_BDD_CAPABILITY_SKIP") != "1" {
		t.Skip("helper process for TestBrowserBDD_capabilityUnsupportedSkipsClearly")
	}

	suite := bdd.NewSuiteFS(t, features, "testdata/features/skip.feature")
	browserbdd.Register(suite, func() browser.Driver { return &noCapabilityDriver{} })
	suite.Run()
}

// noCapabilityDriver implements browser.Driver with no browser-only
// capabilities, enough for portable Visit plus a skipped Click.
type noCapabilityDriver struct {
	path string
}

var _ browser.Driver = (*noCapabilityDriver)(nil)

func (d *noCapabilityDriver) Visit(path string)   { d.path = path }
func (d *noCapabilityDriver) CurrentPath() string { return d.path }
func (d *noCapabilityDriver) Status() int         { return http.StatusOK }
func (d *noCapabilityDriver) Body() string        { return "" }

func (d *noCapabilityDriver) Query(string) webtest.Element { return nil }

func (d *noCapabilityDriver) AssertSee(string)                    {}
func (d *noCapabilityDriver) AssertNotSee(string)                 {}
func (d *noCapabilityDriver) SubmitForm(string, url.Values)       {}
func (d *noCapabilityDriver) Capabilities() browser.Capabilities  { return browser.Capabilities{} }
func (d *noCapabilityDriver) Options() browser.Options            { return browser.DefaultOptions() }
func (d *noCapabilityDriver) QueryElement(string) browser.Element { return nil }
func (d *noCapabilityDriver) Dump() string                        { return "dump" }
func (d *noCapabilityDriver) WaitFor(string) error                { return browser.ErrUnsupportedCapability }
func (d *noCapabilityDriver) Click(string) error                  { return browser.ErrUnsupportedCapability }
func (d *noCapabilityDriver) Fill(string, string) error           { return browser.ErrUnsupportedCapability }
func (d *noCapabilityDriver) Evaluate(string) (any, error) {
	return nil, browser.ErrUnsupportedCapability
}
func (d *noCapabilityDriver) Screenshot() ([]byte, error) {
	return nil, browser.ErrUnsupportedCapability
}
func (d *noCapabilityDriver) HTML() (string, error)   { return "", browser.ErrUnsupportedCapability }
func (d *noCapabilityDriver) HandleDialog(bool) error { return browser.ErrUnsupportedCapability }
