package web_test

import (
	"embed"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jordanbrauer/hex/web"
)

//go:embed testdata
var staticFS embed.FS

func staticSub(t *testing.T, dir string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(staticFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("sub testdata/%s: %v", dir, err)
	}

	return sub
}

// get mounts Static per opts and issues one request against the server.
func get(t *testing.T, opts web.StaticOptions, path string) *httptest.ResponseRecorder {
	t.Helper()

	srv := web.New(web.Options{})
	if err := srv.Static(opts); err != nil {
		t.Fatalf("Static: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func TestStatic_servesEmbeddedAssetsWithDefaults(t *testing.T) {
	opts := web.StaticOptions{FS: staticSub(t, "static")}

	rec := get(t, opts, "/static/css/app.css")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/css/app.css = %d, want 200", rec.Code)
	}

	if body := rec.Body.String(); body != "body { color: rebeccapurple; }\n" {
		t.Errorf("body = %q, want the embedded css", body)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want default no-cache", cc)
	}

	if ct := rec.Header().Get("Content-Type"); ct != "text/css; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/css", ct)
	}
}

func TestStatic_honoursCustomPrefixAndCache(t *testing.T) {
	opts := web.StaticOptions{
		FS:     staticSub(t, "static"),
		Prefix: "assets",
		Cache:  "public, max-age=31536000, immutable",
	}

	rec := get(t, opts, "/assets/app.js")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /assets/app.js = %d, want 200", rec.Code)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q, want immutable", cc)
	}
}

func TestStatic_spaFallbackServesIndexForUnknownPaths(t *testing.T) {
	opts := web.StaticOptions{
		FS:          staticSub(t, "spa"),
		SPAFallback: "index.html",
	}

	for _, path := range []string{"/static/", "/static/settings/profile", "/static/missing.js"} {
		rec := get(t, opts, path)

		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200 (SPA fallback)", path, rec.Code)
		}

		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("GET %s Cache-Control = %q, want no-cache for the entry point", path, cc)
		}
	}

	// Real assets still win over the fallback.
	rec := get(t, opts, "/static/app.css")
	if body := rec.Body.String(); body != "body{}\n" {
		t.Errorf("GET /static/app.css body = %q, want the asset, not the fallback", body)
	}
}

func TestStatic_withoutFallbackUnknownPathsAre404(t *testing.T) {
	opts := web.StaticOptions{FS: staticSub(t, "static")}

	if rec := get(t, opts, "/static/nope.js"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /static/nope.js = %d, want 404", rec.Code)
	}
}

func TestStatic_traversalCannotEscapeTheFS(t *testing.T) {
	opts := web.StaticOptions{FS: staticSub(t, "static")}

	// All of these must not serve testdata/spa/index.html or anything
	// outside the mounted subtree.
	for _, path := range []string{
		"/static/../spa/index.html",
		"/static/..%2fspa/index.html",
		"/static/css/../../spa/index.html",
	} {
		if rec := get(t, opts, path); rec.Code == http.StatusOK {
			t.Errorf("GET %s = 200 (%q served), want traversal blocked", path, rec.Body.String())
		}
	}
}

func TestStatic_requiresFS(t *testing.T) {
	srv := web.New(web.Options{})

	if err := srv.Static(web.StaticOptions{}); err == nil {
		t.Error("Static with nil FS = nil error, want rejection")
	}
}
