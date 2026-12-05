package serve_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/wiki/serve"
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
