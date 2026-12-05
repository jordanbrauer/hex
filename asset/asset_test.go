package asset_test

import (
	"embed"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/asset"
)

//go:embed testdata
var testdataFS embed.FS

func distFS(t *testing.T) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/dist")
	if err != nil {
		t.Fatalf("sub testdata/dist: %v", err)
	}

	return s
}

func get(t *testing.T, a *asset.Assets, path string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	return rec
}

func TestURL_resolvesViteManifestEntries(t *testing.T) {
	a, err := asset.New(asset.Options{FS: distFS(t), ManifestPath: "manifest.json"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	cases := map[string]string{
		"src/app.js":     "/assets/assets/app-4f2c1a.js",
		"/src/theme.css": "/assets/assets/theme-09ab12.css",
		"unmapped.js":    "/assets/unmapped.js", // no manifest entry: passthrough
	}

	for name, want := range cases {
		if got := a.URL(name); got != want {
			t.Errorf("URL(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestURL_withoutManifestPassesNamesThrough(t *testing.T) {
	a, err := asset.New(asset.Options{FS: distFS(t)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if got := a.URL("assets/plain.js"); got != "/assets/assets/plain.js" {
		t.Errorf("URL = %q, want passthrough under the prefix", got)
	}

	if got := a.URL("/assets/plain.js"); got != "/assets/assets/plain.js" {
		t.Errorf("URL with leading slash = %q", got)
	}
}

func TestHandler_servesFilesWithCacheBehavior(t *testing.T) {
	prod, _ := asset.New(asset.Options{FS: distFS(t), Immutable: true})
	dev, _ := asset.New(asset.Options{FS: distFS(t)})

	rec := get(t, prod, "/assets/assets/app-4f2c1a.js")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `console.log("app")`) {
		t.Fatalf("GET app.js = %d %.80q", rec.Code, rec.Body.String())
	}

	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("prod Cache-Control = %q, want immutable", cc)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type = %q", ct)
	}

	rec = get(t, dev, "/assets/assets/plain.js")
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("dev Cache-Control = %q, want no-cache", cc)
	}
}

func TestHandler_headAndUnknownAndTraversal(t *testing.T) {
	a, _ := asset.New(asset.Options{FS: distFS(t)})

	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/assets/assets/plain.js", nil))

	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("HEAD = %d with %d body bytes, want 200 and empty", rec.Code, rec.Body.Len())
	}

	if rec := get(t, a, "/assets/nope.js"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown asset = %d, want 404", rec.Code)
	}

	if rec := get(t, a, "/assets/../../secret"); rec.Code != http.StatusNotFound {
		t.Errorf("traversal = %d, want 404", rec.Code)
	}
}

func TestNew_validatesAndNormalizes(t *testing.T) {
	if _, err := asset.New(asset.Options{}); err == nil {
		t.Error("New without FS = nil error, want rejection")
	}

	a, err := asset.New(asset.Options{FS: distFS(t), Prefix: "static"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if a.Prefix() != "/static/" {
		t.Errorf("Prefix() = %q, want /static/", a.Prefix())
	}

	if _, err := asset.New(asset.Options{FS: distFS(t), ManifestPath: "missing.json"}); err == nil {
		t.Error("New with missing manifest = nil error, want rejection")
	}
}
