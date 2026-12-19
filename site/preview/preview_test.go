package preview_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/site/preview"
)

// fixtureTheme and fixtureLayout are the shared site fixtures the static
// exporter owns (hex/site/export/testdata), so the preview and the artifact
// are exercised against the same theme and layout.
const (
	fixtureTheme  = "../export/testdata/theme"
	fixtureLayout = "../export/testdata/layout/site.toml"
)

// freePort reserves and releases a local port, yielding an address the
// server can bind.
func freePort(t *testing.T) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}

	addr := l.Addr().String()
	_ = l.Close()

	return addr
}

// writeContent builds a small content tree in a temp dir, including the
// project's theme directory (the engine ships no theme).
func writeContent(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	if err := copyTree(fixtureTheme, filepath.Join(dir, "theme")); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	files := map[string]string{
		"index.md":                  "---\ntitle: Home\n---\n\nWelcome. See [[Getting Started]].\n",
		"guides/getting-started.md": "---\ntitle: Getting Started\ntags: [intro]\n---\n\n# Getting Started\n\n> [!NOTE]\n> Notes work.\n\nBack to [[Home]].\n",
	}

	for name, body := range files {
		p := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

// waitFor polls url until it returns 200 or the deadline passes.
func waitFor(t *testing.T, url string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) {
		resp, err := http.Get(url) //nolint:bodyclose,gosec // closed below; URL is the local httptest server the test just started
		if err == nil {
			io.Copy(io.Discard, resp.Body) //nolint:errcheck,gosec // G104: draining the test response body; its error is not actionable
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				return
			}
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("server at %s never became ready", url)
}

func TestServe_rendersTheContentTree(t *testing.T) {
	dir := writeContent(t)
	addr := freePort(t)
	base := "http://" + addr

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() { errCh <- preview.Serve(ctx, preview.Options{Dir: dir, Addr: addr, Title: "Test Docs"}) }()

	waitFor(t, base+"/")

	get := func(path string) string {
		t.Helper()

		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}

		defer func() { _ = resp.Body.Close() }()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, resp.StatusCode)
		}

		return string(body)
	}

	if html := get("/"); !strings.Contains(html, "Test Docs") || !strings.Contains(html, "Guides") {
		t.Errorf("index page missing title/section: %.200q", html)
	}

	if html := get("/guides/getting-started"); !strings.Contains(html, `class="callout callout--note"`) ||
		!strings.Contains(html, "Linked from") {
		t.Errorf("entry page missing callout or backlinks: %.300q", html)
	}

	if body := get("/search-index.json"); !strings.Contains(body, `"id":"/guides/getting-started"`) {
		t.Errorf("search index missing entry: %.200q", body)
	}

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not shut down after context cancel")
	}
}

// readAPIFixture reads one checked-in API fixture from export's testdata.
func readAPIFixture(t *testing.T, name string) string {
	t.Helper()

	body, err := os.ReadFile(filepath.Join("..", "export", "testdata", "api", name)) //nolint:gosec // G304: path is a checked-in fixture
	if err != nil {
		t.Fatalf("read API fixture %s: %v", name, err)
	}

	return string(body)
}

func TestServe_servesTheConfiguredAPIPageAndSpec(t *testing.T) {
	content := writeContent(t)

	writeContentFile(t, content, "site.toml", readAPIFixture(t, "site.toml"))
	writeContentFile(t, content, "openapi.json", readAPIFixture(t, "openapi.json"))

	base, stop := startServe(t, preview.Options{Dir: content, Addr: freePort(t)})

	index := getPage(t, base+"/")
	if !strings.Contains(index, `href="/api"`) {
		t.Errorf("served index missing the API nav tab: %.400q", index)
	}

	page := getPage(t, base+"/api")
	for _, want := range []string{
		"<h1>API</h1>",
		`data-spec-url="/api/openapi.json"`,
		`href="/assets/css/api.css"`,
		`src="/assets/js/api.js"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("served API page missing %q: %.500q", want, page)
		}
	}

	for _, unwanted := range []string{"cdn.", "unpkg.com", "jsdelivr"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("served API page relies on a CDN %q: %.400q", unwanted, page)
		}
	}

	resp, err := http.Get(base + "/api/openapi.json") //nolint:bodyclose,gosec // closed below; URL is the local preview the test just started
	if err != nil {
		t.Fatalf("GET /api/openapi.json: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read /api/openapi.json: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/openapi.json = %d, want 200", resp.StatusCode)
	}

	if got, want := string(body), readAPIFixture(t, "openapi.json"); got != want {
		t.Errorf("served /api/openapi.json = %q, want the configured spec", got)
	}

	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("GET /api/openapi.json Content-Type = %q, want application/json", ct)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_hidesAPIWhenUnconfigured(t *testing.T) {
	content := writeContent(t)

	base, stop := startServe(t, preview.Options{Dir: content, Addr: freePort(t)})

	if index := getPage(t, base+"/"); strings.Contains(index, `href="/api"`) {
		t.Errorf("unconfigured preview rendered an API nav tab: %.400q", index)
	}

	for _, route := range []string{"/api", "/api/openapi.json"} {
		resp, err := http.Get(base + route) //nolint:bodyclose,gosec // closed below; URL is the local preview the test just started
		if err != nil {
			t.Fatalf("GET %s: %v", route, err)
		}

		_ = resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 for an unconfigured API page", route, resp.StatusCode)
		}
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_referencesRemoteAPISpecWithoutServingLocalArtifact(t *testing.T) {
	content := writeContent(t)

	writeContentFile(t, content, "site.toml", readAPIFixture(t, "remote.toml"))

	base, stop := startServe(t, preview.Options{Dir: content, Addr: freePort(t)})

	page := getPage(t, base+"/api")
	if !strings.Contains(page, `data-spec-url="https://api.example.com/openapi.json"`) {
		t.Errorf("served API page did not point at the remote spec URL: %.400q", page)
	}

	resp, err := http.Get(base + "/api/openapi.json") //nolint:bodyclose,gosec // closed below; URL is the local preview the test just started
	if err != nil {
		t.Fatalf("GET /api/openapi.json: %v", err)
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /api/openapi.json = %d, want 404 for a remote spec source", resp.StatusCode)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_configRedirectsAnswerPermanentRedirects(t *testing.T) {
	base, stop := startServe(t, preview.Options{
		Dir:      filepath.Join("..", "export", "testdata", "redirect-content"),
		Addr:     freePort(t),
		ThemeDir: fixtureTheme,
	})

	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	cases := map[string]string{
		"/old-guides":     "/guides/",
		"/legacy/install": "/guides/install",
		"/install":        "/guides/install",
	}

	for path, want := range cases {
		resp, err := client.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}

		_ = resp.Body.Close()

		if resp.StatusCode != http.StatusMovedPermanently {
			t.Errorf("GET %s = %d, want 301", path, resp.StatusCode)
			continue
		}

		if loc := resp.Header.Get("Location"); loc != want {
			t.Errorf("GET %s Location = %q, want %q", path, loc, want)
		}
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_honoursTheConfiguredAssetPrefix(t *testing.T) {
	content := t.TempDir()

	if err := copyTree(filepath.Join("..", "export", "testdata", "redirect-content"), content); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}

	writeSiteToml(t, content, filepath.Join("..", "export", "testdata", "site-redirects", "custom-asset-prefix.toml"))

	base, stop := startServe(t, preview.Options{Dir: content, Addr: freePort(t), ThemeDir: fixtureTheme})

	if css := getPage(t, base+"/static/chroma.css"); !strings.Contains(css, ".chroma") {
		t.Errorf("GET /static/chroma.css = %.80q, want the theme stylesheet", css)
	}

	if status := statusOf(t, base+"/assets/chroma.css"); status != http.StatusNotFound {
		t.Errorf("GET /assets/chroma.css = %d, want 404 under the custom prefix", status)
	}

	if page := getPage(t, base+"/"); !strings.Contains(page, `href="/static/chroma.css"`) {
		t.Errorf("index page did not resolve asset URLs under /static/: %.300q", page)
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := client.Get(base + "/assets/legacy")
	if err != nil {
		t.Fatalf("GET /assets/legacy: %v", err)
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusMovedPermanently || resp.Header.Get("Location") != "/guides/install" {
		t.Errorf("GET /assets/legacy = %d %q, want 301 /guides/install", resp.StatusCode, resp.Header.Get("Location"))
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_assetPrefixOptionOverridesTheDefault(t *testing.T) {
	dir := writeContent(t)
	base, stop := startServe(t, preview.Options{Dir: dir, Addr: freePort(t), AssetPrefix: "/static/"})

	if css := getPage(t, base+"/static/chroma.css"); !strings.Contains(css, ".chroma") {
		t.Errorf("GET /static/chroma.css = %.80q, want the theme stylesheet", css)
	}

	if status := statusOf(t, base+"/assets/chroma.css"); status != http.StatusNotFound {
		t.Errorf("GET /assets/chroma.css = %d, want 404 under the custom prefix", status)
	}

	if page := getPage(t, base+"/"); !strings.Contains(page, `href="/static/chroma.css"`) {
		t.Errorf("index page did not resolve asset URLs under /static/: %.300q", page)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_rejectsARedirectUnderTheConfiguredAssetPrefix(t *testing.T) {
	content := t.TempDir()

	if err := copyTree(filepath.Join("..", "export", "testdata", "redirect-content"), content); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}

	writeSiteToml(t, content, filepath.Join("..", "export", "testdata", "site-redirects", "custom-asset-prefix-collision.toml"))

	err := preview.Serve(context.Background(), preview.Options{Dir: content, Addr: freePort(t), ThemeDir: fixtureTheme})
	if err == nil || !strings.Contains(err.Error(), "collides with the asset tree") {
		t.Fatalf("Serve with a redirect under the asset prefix = %v, want an asset-tree collision", err)
	}
}

func TestServe_rejectsARedirectUnderTheConfiguredAssetPrefixWithoutAssets(t *testing.T) {
	content := t.TempDir()

	if err := copyTree(filepath.Join("..", "export", "testdata", "redirect-content"), content); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}

	writeSiteToml(t, content, filepath.Join("..", "export", "testdata", "site-redirects", "custom-asset-prefix-collision.toml"))

	// A theme with no assets resolves no asset set, but the configured prefix
	// still reaches redirect validation.
	err := preview.Serve(context.Background(), preview.Options{
		Dir:      content,
		Addr:     freePort(t),
		ThemeDir: filepath.Join("..", "provider", "testdata", "theme-bare"),
	})
	if err == nil || !strings.Contains(err.Error(), "collides with the asset tree") {
		t.Fatalf("Serve without assets and a redirect under the asset prefix = %v, want an asset-tree collision", err)
	}
}

func TestServe_rejectsUnsafeAssetPrefix(t *testing.T) {
	err := preview.Serve(context.Background(), preview.Options{
		Dir:         writeContent(t),
		Addr:        freePort(t),
		AssetPrefix: "../outside/",
	})
	if err == nil || !strings.Contains(err.Error(), "asset prefix") {
		t.Fatalf("Serve with unsafe asset prefix = %v, want an asset-prefix error", err)
	}
}

func TestServe_rejectsMissingContentDirectory(t *testing.T) {
	err := preview.Serve(context.Background(), preview.Options{Dir: filepath.Join(os.TempDir(), "definitely-not-here-wiki"), Addr: freePort(t)})
	if err == nil || !strings.Contains(err.Error(), "content directory") {
		t.Fatalf("Serve with missing dir = %v, want content-directory error", err)
	}
}

func TestServe_servesOnAPreboundListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("bind listener: %v", err)
	}

	base, stop := startServe(t, preview.Options{Dir: writeContent(t), Title: "Test Docs", Listener: listener})

	if html := getPage(t, base+"/"); !strings.Contains(html, "Test Docs") {
		t.Errorf("index page missing title: %.200q", html)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_returnsABindErrorPromptlyWhenAddressIsInUse(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("bind occupied listener: %v", err)
	}

	defer func() { _ = occupied.Close() }()

	content := writeContent(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() {
		errCh <- preview.Serve(ctx, preview.Options{Dir: content, Addr: occupied.Addr().String()})
	}()

	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "listen") {
			t.Fatalf("Serve on occupied address = %v, want listen error", err)
		}
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("Serve on occupied address did not return promptly")
	}
}

// copyTree copies a directory tree.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}

		target := filepath.Join(dst, rel)

		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}

		data, err := os.ReadFile(p) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			return err
		}

		return os.WriteFile(target, data, 0o600) //nolint:gosec // G703: both paths are test-owned scratch/fixture directories
	})
}

// waitForBody polls url until its body contains want or the deadline passes,
// returning the last body seen.
func waitForBody(t *testing.T, url, want string) string {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	var last string

	for time.Now().Before(deadline) {
		resp, err := http.Get(url) //nolint:bodyclose,gosec // closed below; URL is the local httptest server the test just started
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()

			last = string(body)

			if resp.StatusCode == http.StatusOK && strings.Contains(last, want) {
				return last
			}
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("%s never contained %q (last body: %.300q)", url, want, last)

	return last
}

// getPage fetches path and returns the body, failing on a non-200.
func getPage(t *testing.T, url string) string {
	t.Helper()

	resp, err := http.Get(url) //nolint:bodyclose,gosec // closed below; URL is the local httptest server the test just started
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", url, resp.StatusCode)
	}

	return string(body)
}

// rewrite replaces a content file, as an editor save would.
func rewrite(t *testing.T, dir, name, body string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatalf("rewrite %s: %v", name, err)
	}
}

// logCapture records the messages slog.Default handles during a test.
type logCapture struct {
	mu       sync.Mutex
	messages []string
}

// captureLogs installs a recording slog handler for the rest of the test.
func captureLogs(t *testing.T) *logCapture {
	t.Helper()

	capture := &logCapture{}
	previous := slog.Default()

	slog.SetDefault(slog.New(capture))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return capture
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }

func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	line := r.Message

	r.Attrs(func(a slog.Attr) bool {
		line += " " + a.Key + "=" + a.Value.String()
		return true
	})

	c.messages = append(c.messages, line)

	return nil
}

func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler { return c }

func (c *logCapture) WithGroup(string) slog.Handler { return c }

// has reports whether a logged line contains message (message plus attrs).
func (c *logCapture) has(message string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, m := range c.messages {
		if strings.Contains(m, message) {
			return true
		}
	}

	return false
}

// all returns the recorded lines, for failure messages.
func (c *logCapture) all() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]string(nil), c.messages...)
}

// waitForLog waits until a captured line contains message, so a test can react
// to the actual rebuild instead of sleeping for a fixed interval.
func waitForLog(t *testing.T, c *logCapture, message string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		if c.has(message) {
			return
		}

		time.Sleep(25 * time.Millisecond)
	}

	t.Fatalf("log never contained %q: %v", message, c.all())
}

func TestServe_watchRebuildsOnContentChange(t *testing.T) {
	dir := writeContent(t)
	addr := freePort(t)
	base := "http://" + addr

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() {
		errCh <- preview.Serve(ctx, preview.Options{Dir: dir, Addr: addr, Title: "Test Docs", Watch: true})
	}()

	waitFor(t, base+"/guides/getting-started")

	rewrite(t, dir, "guides/getting-started.md", "---\ntitle: Getting Started\ntags: [intro]\n---\n\n# Getting Started\n\nEdited while serving.\n")

	page := waitForBody(t, base+"/guides/getting-started", "Edited while serving.")
	if strings.Contains(page, "Notes work.") {
		t.Errorf("edited entry kept the old body: %.300q", page)
	}

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not shut down after context cancel")
	}
}

func TestServe_watchKeepsThePreviousSiteOnBrokenEdit(t *testing.T) {
	dir := writeContent(t)
	addr := freePort(t)
	base := "http://" + addr

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() {
		errCh <- preview.Serve(ctx, preview.Options{Dir: dir, Addr: addr, Title: "Test Docs", Watch: true})
	}()

	capture := captureLogs(t)

	waitFor(t, base+"/guides/getting-started")

	rewrite(t, dir, "guides/getting-started.md", "---\ntitle: [unterminated\n---\n\nBody\n")

	waitForLog(t, capture, "site: rebuild failed; serving the previous site")

	if capture.has("site: rebuilt") {
		t.Error("broken edit rebuilt the site")
	}

	page := getPage(t, base+"/guides/getting-started")
	if !strings.Contains(page, "Notes work.") {
		t.Errorf("broken edit replaced the served page: %.300q", page)
	}

	// The watcher must survive the failure and rebuild on the next good edit.
	rewrite(t, dir, "guides/getting-started.md", "---\ntitle: Getting Started\n---\n\n# Getting Started\n\nRecovered after the failure.\n")
	waitForBody(t, base+"/guides/getting-started", "Recovered after the failure.")

	waitForLog(t, capture, "site: rebuilt")

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not shut down after context cancel")
	}
}

// mcpInitializeBody is a minimal JSON-RPC initialize request, as a raw
// streamable-HTTP client would POST it.
const mcpInitializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"serve-test","version":"0"}}}`

// startServe boots serve in the background, waits for the site to answer on
// its address, and returns that base URL plus a stop function that cancels
// the context and waits for the kernel to drain.
func startServe(t *testing.T, opts preview.Options) (string, func() error) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	errCh := make(chan error, 1)

	go func() { errCh <- preview.Serve(ctx, opts) }()

	addr := opts.Addr
	if opts.Listener != nil {
		addr = opts.Listener.Addr().String()
	}

	base := "http://" + addr
	deadline := time.Now().Add(5 * time.Second)

	for {
		// An early Serve failure (a misconfigured kernel, e.g. a missing mcp
		// config source) must surface here, not as a readiness timeout.
		select {
		case err := <-errCh:
			t.Fatalf("Serve exited before becoming ready: %v", err)
		default:
		}

		resp, err := httpClient.Get(base + "/") //nolint:bodyclose // closed below
		if err == nil {
			io.Copy(io.Discard, resp.Body) //nolint:errcheck,gosec // G104: draining the test response body; its error is not actionable
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				break
			}
		}

		if time.Now().After(deadline) {
			t.Fatalf("server at %s never became ready", base)
		}

		time.Sleep(50 * time.Millisecond)
	}

	stop := func() error {
		cancel()

		select {
		case err := <-errCh:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("Serve did not shut down after context cancel")

			return nil
		}
	}

	return base, stop
}

// httpClient bounds the readiness and probe requests so a hung route can
// never hang the test.
var httpClient = &http.Client{Timeout: 10 * time.Second}

// statusOf fetches url and returns only the status code.
func statusOf(t *testing.T, url string) int {
	t.Helper()

	resp, err := httpClient.Get(url) //nolint:bodyclose // closed below
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}

	defer func() { _ = resp.Body.Close() }()

	io.Copy(io.Discard, resp.Body) //nolint:errcheck,gosec // G104: draining the test response body; its error is not actionable

	return resp.StatusCode
}

// postJSON POSTs a JSON-RPC body the way a streamable-HTTP MCP client does
// and returns the status code and response body.
func postJSON(t *testing.T, url, body string) (int, string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build POST %s: %v", url, err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}

	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read POST %s: %v", url, err)
	}

	return resp.StatusCode, string(data)
}

func TestServe_mcpFlagOffLeavesNoMCPRoute(t *testing.T) {
	capture := captureLogs(t)

	base, stop := startServe(t, preview.Options{
		Dir: writeContent(t), Addr: freePort(t), Title: "Test Docs",
	})

	// Without mcp/provider there is no /mcp route: GET falls through to the
	// site's catch-all 404, and a JSON-RPC POST cannot reach a handler.
	if status := statusOf(t, base+"/mcp"); status != http.StatusNotFound {
		t.Errorf("GET /mcp = %d, want 404 with --mcp off", status)
	}

	status, body := postJSON(t, base+"/mcp", mcpInitializeBody)
	if status < 400 || status >= 500 {
		t.Errorf("POST /mcp = %d %.200q, want a 4xx with --mcp off", status, body)
	}

	if capture.has("MCP endpoint") {
		t.Errorf("--mcp off logged an MCP endpoint: %v", capture.all())
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

func TestServe_mcpFlagExposesTheSiteTools(t *testing.T) {
	addr := freePort(t)
	capture := captureLogs(t)

	base, stop := startServe(t, preview.Options{
		Dir: writeContent(t), Addr: addr, Title: "Test Docs", MCP: true,
	})

	// The startup line names the endpoint. Its default path proves the
	// embedded mcp config namespace decoded: a missing mcp/provider Configs
	// source fails mcp/provider.Register (unknown namespace), not just this
	// line.
	if !capture.has("site: MCP endpoint exposed addr=" + addr) {
		t.Errorf("startup log missing the MCP endpoint line: %v", capture.all())
	}

	if !capture.has("path=/mcp") {
		t.Errorf("endpoint line does not carry the configured path: %v", capture.all())
	}

	c, err := mcpclient.NewStreamableHttpClient(base + "/mcp")
	if err != nil {
		t.Fatalf("MCP client: %v", err)
	}

	t.Cleanup(func() { _ = c.Close() })

	initReq := mcplib.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcplib.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcplib.Implementation{Name: "serve-test", Version: "0"}

	if _, err := c.Initialize(context.Background(), initReq); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	tools, err := c.ListTools(context.Background(), mcplib.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	names := map[string]bool{}

	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}

	for _, want := range []string{"search_wiki", "get_entry", "list_sections", "list_tags"} {
		if !names[want] {
			t.Errorf("MCP tool %q not registered through serve (have %v)", want, names)
		}
	}

	// The tools must read the site the command serves, not a fixture.
	call := mcplib.CallToolRequest{}
	call.Params.Name = "search_wiki"
	call.Params.Arguments = map[string]any{"query": "getting started"}

	res, err := c.CallTool(context.Background(), call)
	if err != nil {
		t.Fatalf("CallTool search_wiki: %v", err)
	}

	text, ok := res.Content[0].(mcplib.TextContent)
	if !ok || !strings.Contains(text.Text, "/guides/getting-started") {
		t.Errorf("search_wiki result = %+v, want the served getting-started entry", res.Content)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

// TestServe_assetsAreRevalidatedNotImmutable guards the theme-asset caching
// rule: filenames are unhashed, so a year-long immutable cache would pin a
// stale stylesheet after any edit. Production mode must not send immutable.
func TestServe_assetsAreRevalidatedNotImmutable(t *testing.T) {
	dir := writeContent(t)
	addr := freePort(t)
	base := "http://" + addr

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() { errCh <- preview.Serve(ctx, preview.Options{Dir: dir, Addr: addr}) }()

	waitFor(t, base+"/")

	resp, err := http.Get(base + "/assets/chroma.css")
	if err != nil {
		t.Fatalf("GET chroma.css: %v", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chroma.css status = %d", resp.StatusCode)
	}

	if cc := resp.Header.Get("Cache-Control"); strings.Contains(cc, "immutable") {
		t.Fatalf("Cache-Control = %q for an unhashed asset; theme edits would never reach the browser", cc)
	}

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not shut down after context cancel")
	}
}

// writeSiblingProject lays out a content tree with its theme and its built
// frontend as siblings — the conventional fallback layout — and returns the
// content directory. Nothing is configured: the layout is resolved from the
// tree.
func writeSiblingProject(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	content := filepath.Join(root, "content")

	writeContentFile(t, content, "index.md", "---\ntitle: Home\n---\n\nWelcome to the sibling project.\n")

	if err := copyTree(fixtureTheme, filepath.Join(root, "theme")); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	writeStylesheet(t, filepath.Join(root, "public"), "sibling stylesheet")

	return content
}

// writeContentFile writes one markdown file into dir.
func writeContentFile(t *testing.T, dir, name, body string) {
	t.Helper()

	path := filepath.Join(dir, name)

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}

	if err := os.WriteFile(path, []byte(body), 0o600); err != nil { //nolint:gosec // G703: both paths are test-owned scratch/fixture directories
		t.Fatalf("write %s: %v", name, err)
	}
}

// writeStylesheet puts a marker stylesheet into a project's built frontend
// directory, at the path a conventional public/ frontend builds to.
func writeStylesheet(t *testing.T, dir, marker string) {
	t.Helper()

	css := filepath.Join(dir, "css")

	if err := os.MkdirAll(css, 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", css, err)
	}

	if err := os.WriteFile(filepath.Join(css, "app.css"), []byte("/* "+marker+" */\nbody{color:#111}\n"), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}
}

// TestServe_zeroFlagsServesTheSiblingLayout proves the zero-flag preview: a
// content tree whose theme and frontend build sit beside it needs no
// --theme/--assets, and the stylesheet the frontend provides answers 200.
func TestServe_zeroFlagsServesTheSiblingLayout(t *testing.T) {
	content := writeSiblingProject(t)

	base, stop := startServe(t, preview.Options{Dir: content, Addr: freePort(t)})

	if css := getPage(t, base+"/assets/css/app.css"); !strings.Contains(css, "sibling stylesheet") {
		t.Errorf("GET /assets/css/app.css = %q, want the sibling public/ stylesheet", css)
	}

	// chroma.css is a theme-owned file, so serving it proves the theme came
	// from the sibling theme/ dir rather than a default.
	if status := statusOf(t, base+"/assets/chroma.css"); status != http.StatusOK {
		t.Errorf("GET /assets/chroma.css = %d, want 200 from the sibling theme", status)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

// TestServe_zeroFlagsServesTheLayoutDeclaredInSiteToml proves site.toml's
// theme/assets keys drive resolution: the dirs are deliberately non-standard
// and live outside the content tree, so only the config can find them.
func TestServe_zeroFlagsServesTheLayoutDeclaredInSiteToml(t *testing.T) {
	root := t.TempDir()
	content := filepath.Join(root, "site", "content")

	writeContentFile(t, content, "index.md", "---\ntitle: Home\n---\n\nWelcome to the configured project.\n")

	if err := copyTree(fixtureTheme, filepath.Join(root, "brand-theme")); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	writeStylesheet(t, filepath.Join(root, "bundle"), "configured stylesheet")
	writeSiteToml(t, content, fixtureLayout)

	base, stop := startServe(t, preview.Options{Dir: content, Addr: freePort(t)})

	if css := getPage(t, base+"/assets/css/app.css"); !strings.Contains(css, "configured stylesheet") {
		t.Errorf("GET /assets/css/app.css = %q, want the site.toml-declared bundle stylesheet", css)
	}

	if status := statusOf(t, base+"/assets/chroma.css"); status != http.StatusOK {
		t.Errorf("GET /assets/chroma.css = %d, want 200 from the site.toml-declared theme", status)
	}

	if err := stop(); err != nil {
		t.Errorf("Serve returned error: %v", err)
	}
}

// writeSiteToml copies a site.toml fixture into a content directory.
func writeSiteToml(t *testing.T, content, fixture string) {
	t.Helper()

	body, err := os.ReadFile(fixture) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read %s: %v", fixture, err)
	}

	writeContentFile(t, content, "site.toml", string(body))
}

// TestServe_reportsTheMissingThemeWhenNothingResolves keeps the clear error a
// project without any theme gets: it names the conventional path and how to
// supply one.
func TestServe_reportsTheMissingThemeWhenNothingResolves(t *testing.T) {
	dir := t.TempDir()
	writeContentFile(t, dir, "index.md", "---\ntitle: Home\n---\n\nBody.\n")

	err := preview.Serve(context.Background(), preview.Options{Dir: dir, Addr: freePort(t)})
	if err == nil || !strings.Contains(err.Error(), "theme") {
		t.Fatalf("Serve with no theme = %v, want a missing-theme error", err)
	}

	for _, want := range []string{"site.toml", "pass --theme"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing-theme error %q does not mention %q", err, want)
		}
	}
}
