package serve_test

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

	"github.com/jordanbrauer/hex/cmd/hex/app/command/site/serve"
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

	if err := copyTree("../testdata/theme", filepath.Join(dir, "theme")); err != nil {
		t.Fatalf("copy fixture theme: %v", err)
	}

	files := map[string]string{
		"index.md":                  "---\ntitle: Home\n---\n\nWelcome. See [[Getting Started]].\n",
		"guides/getting-started.md": "---\ntitle: Getting Started\ntags: [intro]\n---\n\n# Getting Started\n\n> [!NOTE]\n> Notes work.\n\nBack to [[Home]].\n",
	}

	for name, body := range files {
		p := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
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
		resp, err := http.Get(url) //nolint:bodyclose // closed below
		if err == nil {
			io.Copy(io.Discard, resp.Body) //nolint:errcheck
			resp.Body.Close()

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

	go func() { errCh <- serve.Serve(ctx, serve.Options{Dir: dir, Addr: addr, Title: "Test Docs"}) }()

	waitFor(t, base+"/")

	get := func(path string) string {
		t.Helper()

		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}

		defer resp.Body.Close()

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

func TestServe_rejectsMissingContentDirectory(t *testing.T) {
	err := serve.Serve(context.Background(), serve.Options{Dir: filepath.Join(os.TempDir(), "definitely-not-here-wiki"), Addr: freePort(t)})
	if err == nil || !strings.Contains(err.Error(), "content directory") {
		t.Fatalf("Serve with missing dir = %v, want content-directory error", err)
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
			return os.MkdirAll(target, 0o755)
		}

		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}

		return os.WriteFile(target, data, 0o644)
	})
}

// waitForBody polls url until its body contains want or the deadline passes,
// returning the last body seen.
func waitForBody(t *testing.T, url, want string) string {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	var last string

	for time.Now().Before(deadline) {
		resp, err := http.Get(url) //nolint:bodyclose // closed below
		if err == nil {
			body, _ := io.ReadAll(resp.Body) //nolint:errcheck
			resp.Body.Close()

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

	resp, err := http.Get(url) //nolint:bodyclose // closed below
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}

	defer resp.Body.Close()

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

	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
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

	c.messages = append(c.messages, r.Message)

	return nil
}

func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler { return c }

func (c *logCapture) WithGroup(string) slog.Handler { return c }

// has reports whether message was logged.
func (c *logCapture) has(message string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, m := range c.messages {
		if m == message {
			return true
		}
	}

	return false
}

func TestServe_watchRebuildsOnContentChange(t *testing.T) {
	dir := writeContent(t)
	addr := freePort(t)
	base := "http://" + addr

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() {
		errCh <- serve.Serve(ctx, serve.Options{Dir: dir, Addr: addr, Title: "Test Docs", Watch: true})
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
		errCh <- serve.Serve(ctx, serve.Options{Dir: dir, Addr: addr, Title: "Test Docs", Watch: true})
	}()

	capture := captureLogs(t)

	waitFor(t, base+"/guides/getting-started")

	rewrite(t, dir, "guides/getting-started.md", "---\ntitle: [unterminated\n---\n\nBody\n")

	// Long enough for a poll, the debounce, and a failed rebuild.
	time.Sleep(3 * time.Second)

	if !capture.has("site: rebuild failed; serving the previous site") {
		t.Error("broken edit never reached a rebuild attempt (no failure logged)")
	}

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

	if !capture.has("site: rebuilt") {
		t.Error("recovery edit did not log a rebuild")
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

func TestServe_devFlagTurnsWatchingOn(t *testing.T) {
	dir := writeContent(t)
	addr := freePort(t)
	base := "http://" + addr

	cmd := serve.New(nil)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{dir, "--addr", addr, "--dev", "--title", "Test Docs"})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() { errCh <- cmd.ExecuteContext(ctx) }()

	waitFor(t, base+"/guides/getting-started")

	// No --watch flag: --dev alone must enable the watcher.
	rewrite(t, dir, "guides/getting-started.md", "---\ntitle: Getting Started\n---\n\n# Getting Started\n\nWatching because of the dev flag.\n")
	waitForBody(t, base+"/guides/getting-started", "Watching because of the dev flag.")

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("ExecuteContext returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve command did not shut down after context cancel")
	}
}

func TestServe_watchFlagCanBeDisabledUnderDev(t *testing.T) {
	dir := writeContent(t)
	addr := freePort(t)
	base := "http://" + addr

	cmd := serve.New(nil)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{dir, "--addr", addr, "--dev", "--watch=false", "--title", "Test Docs"})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)

	go func() { errCh <- cmd.ExecuteContext(ctx) }()

	waitFor(t, base+"/guides/getting-started")

	rewrite(t, dir, "guides/getting-started.md", "---\ntitle: Getting Started\n---\n\n# Getting Started\n\nShould not appear.\n")

	// Long enough for a poll and a debounce, had watching been on.
	time.Sleep(2 * time.Second)

	if page := getPage(t, base+"/guides/getting-started"); strings.Contains(page, "Should not appear.") {
		t.Error("--watch=false still rebuilt the site")
	}

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("ExecuteContext returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve command did not shut down after context cancel")
	}
}
