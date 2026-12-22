package wiki_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/site/preview"
	"github.com/jordanbrauer/hex/webtest/browser/chromedp"
)

// TestBrowserSmoke_docsWiki exercises the documentation site's client-side
// behaviour in a real browser: the theme toggle, the search palette, and one
// htmx search swap. It skips when the docs/wiki frontend has not been built
// (`just frontend`) or no Chrome-family browser is available; CI's browser job
// builds the frontend and sets HEX_REQUIRE_BROWSER=1 so the scenario must run.
func TestBrowserSmoke_docsWiki(t *testing.T) {
	requireBrowser := os.Getenv("HEX_REQUIRE_BROWSER") == "1"

	if _, err := os.Stat(filepath.Join("..", "..", "dist", "wiki", "assets", "js", "app.js")); err != nil {
		if requireBrowser {
			t.Fatalf("docs/wiki frontend is not built (run `just frontend`): %v", err)
		}

		t.Skipf("docs/wiki frontend is not built (run `just frontend`): %v", err)
	}

	base, stop := startDocsPreview(t)
	defer stop()

	driver, err := chromedp.New(t,
		chromedp.WithBaseURL(base),
		chromedp.WithTimeout(15*time.Second))
	if errors.Is(err, chromedp.ErrBrowserUnavailable) {
		if requireBrowser {
			t.Fatalf("browser required but unavailable: %v", err)
		}

		t.Skipf("browser unavailable: %v", err)
	}

	if err != nil {
		t.Fatalf("start browser: %v", err)
	}

	captureFailureArtifacts(t, driver)

	t.Run("theme toggle persists a theme", func(t *testing.T) {
		smokeThemeToggle(t, driver)
	})

	t.Run("search palette opens and returns results", func(t *testing.T) {
		smokeSearchPalette(t, driver)
	})

	t.Run("htmx search swaps the results fragment", func(t *testing.T) {
		smokeHTMXSearch(t, driver)
	})
}

func smokeThemeToggle(t *testing.T, driver *chromedp.Driver) {
	t.Helper()

	driver.Visit("/")
	driver.AssertSee("hex")
	driver.Query("h1").HasText("hex")
	driver.Query("[data-theme-toggle]").Exists()

	if err := driver.Click("[data-theme-toggle]"); err != nil {
		t.Fatalf("click theme toggle: %v", err)
	}

	if err := driver.WaitFor(`[data-theme-toggle][aria-label="Theme: light"]`); err != nil {
		t.Fatalf("wait for light theme: %v", err)
	}

	driver.Query("html").HasAttributeValue("data-theme", "light")

	if err := driver.Click("[data-theme-toggle]"); err != nil {
		t.Fatalf("click theme toggle again: %v", err)
	}

	if err := driver.WaitFor(`[data-theme-toggle][aria-label="Theme: dark"]`); err != nil {
		t.Fatalf("wait for dark theme: %v", err)
	}

	driver.Query("html").HasAttributeValue("data-theme", "dark")

	// The inline head script applies the persisted theme on reload.
	driver.Visit("/")
	driver.Query("html").HasAttributeValue("data-theme", "dark")
}

func smokeSearchPalette(t *testing.T, driver *chromedp.Driver) {
	t.Helper()

	driver.Visit("/")

	if err := driver.Click("[data-search-open]"); err != nil {
		t.Fatalf("open search palette: %v", err)
	}

	if err := driver.WaitFor("[data-search-dialog]"); err != nil {
		t.Fatalf("wait for search dialog: %v", err)
	}

	if err := driver.Fill("[data-search-input]", "testing"); err != nil {
		t.Fatalf("fill search query: %v", err)
	}

	if err := driver.WaitFor("[data-search-results] a"); err != nil {
		t.Fatalf("wait for search results: %v", err)
	}

	driver.Query("[data-search-results]").HasText("Testing")
}

func smokeHTMXSearch(t *testing.T, driver *chromedp.Driver) {
	t.Helper()

	driver.Visit("/search")
	driver.Query("#search-results").Exists()

	if err := driver.Fill("#q", "testing"); err != nil {
		t.Fatalf("fill htmx search input: %v", err)
	}

	if err := driver.WaitFor("#search-results .search-results a"); err != nil {
		t.Fatalf("wait for htmx search results: %v", err)
	}

	driver.Query("#search-results .search-results").HasText("Testing")
}

func startDocsPreview(t testing.TB) (string, func()) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("bind docs preview listener: %v", err)
	}

	base := "http://" + listener.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)

	go func() {
		errCh <- preview.Serve(ctx, preview.Options{Dir: "content", Listener: listener})
	}()

	if err := waitForPreviewReady(base, errCh, 30*time.Second); err != nil {
		cancel()
		t.Fatal(err)
	}

	var once bool
	stop := func() {
		if once {
			return
		}

		once = true
		cancel()

		select {
		case err := <-errCh:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("docs preview shutdown: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("docs preview did not shut down")
		}
	}

	t.Cleanup(stop)

	return base, stop
}

// waitForPreviewReady waits until base answers 200, failing immediately with
// the Serve error when startup exits instead of waiting out the timeout.
func waitForPreviewReady(base string, serveErr <-chan error, timeout time.Duration) error {
	// The preview gates its listener until boot finishes, so a request can sit
	// queued for the whole startup. Wait on it rather than timing out and
	// polling again, which would pile up abandoned connections.
	client := &http.Client{Timeout: timeout}
	deadline := time.Now().Add(timeout)

	for {
		select {
		case err := <-serveErr:
			if err != nil {
				return fmt.Errorf("docs preview at %s failed to start: %w", base, err)
			}

			return fmt.Errorf("docs preview at %s exited before becoming ready", base)
		default:
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("docs preview at %s never became ready within %s", base, timeout)
		}

		resp, err := client.Get(base + "/") //nolint:bodyclose,gosec // local preview server started by the test; body closed below
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}

		time.Sleep(250 * time.Millisecond)
	}
}

func TestWaitForPreviewReady_returnsServeErrorPromptly(t *testing.T) {
	sentinel := errors.New("site preview: listen 127.0.0.1:1234: address already in use")
	errCh := make(chan error, 1)
	errCh <- sentinel

	started := time.Now()

	err := waitForPreviewReady("http://127.0.0.1:1", errCh, 10*time.Second)
	if !errors.Is(err, sentinel) {
		t.Fatalf("waitForPreviewReady error = %v, want wrapped Serve error", err)
	}

	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("waitForPreviewReady took %s, want prompt failure", elapsed)
	}
}

func captureFailureArtifacts(t *testing.T, driver *chromedp.Driver) {
	t.Helper()

	dir := os.Getenv("HEX_BROWSER_ARTIFACTS")
	if dir == "" {
		return
	}

	t.Cleanup(func() {
		if !t.Failed() {
			return
		}

		if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // artifact directory comes from the operator-set HEX_BROWSER_ARTIFACTS env var
			t.Logf("browser artifacts: mkdir %s: %v", dir, err)

			return
		}

		if png, err := driver.Screenshot(); err == nil {
			if err := os.WriteFile(filepath.Join(dir, "docs-wiki-smoke.png"), png, 0o600); err != nil { //nolint:gosec // artifact path comes from the operator-set HEX_BROWSER_ARTIFACTS env var
				t.Logf("browser artifacts: write screenshot: %v", err)
			}
		}

		dump := driver.Dump()
		if !strings.Contains(dump, "body:") {
			dump += "\nbody:\n(no rendered body)"
		}

		if err := os.WriteFile(filepath.Join(dir, "docs-wiki-smoke.html"), []byte(dump), 0o600); err != nil { //nolint:gosec // artifact path comes from the operator-set HEX_BROWSER_ARTIFACTS env var
			t.Logf("browser artifacts: write html dump: %v", err)
		}
	})
}
