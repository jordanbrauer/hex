package asset_test

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/disk"
	"github.com/jordanbrauer/hex/disk/local"
)

//go:embed testdata
var testdataFS embed.FS

// disk.Disk satisfies the narrow Source without hex/asset importing hex/disk
// in production: the framework's storage contract is enough.
var _ asset.Source = disk.Disk(nil)

func distFS(t *testing.T) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/dist")
	if err != nil {
		t.Fatalf("sub testdata/dist: %v", err)
	}

	return s
}

func distSource(t *testing.T) asset.Source {
	t.Helper()

	return asset.FromFS(distFS(t))
}

func get(t *testing.T, a *asset.Assets, path string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	return rec
}

func TestSource_fromFSReadsFilesAndRejectsDirectories(t *testing.T) {
	src := asset.FromFS(distFS(t))
	ctx := context.Background()

	data, err := src.Get(ctx, "assets/plain.js")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if !strings.Contains(string(data), `console.log("plain")`) {
		t.Errorf("Get = %.60q, want the fixture bytes", data)
	}

	r, err := src.Reader(ctx, "assets/plain.js")
	if err != nil {
		t.Fatalf("Reader: %v", err)
	}

	streamed, err := io.ReadAll(r)
	_ = r.Close()

	if err != nil || string(streamed) != string(data) {
		t.Errorf("Reader = %.60q (err %v), want Get bytes", streamed, err)
	}

	size, err := src.Size(ctx, "assets/plain.js")
	if err != nil || size != int64(len(data)) {
		t.Errorf("Size = %d (err %v), want %d", size, err, len(data))
	}

	if _, err := src.LastModified(ctx, "assets/plain.js"); err != nil {
		t.Errorf("LastModified: %v", err)
	}

	stamped := fstest.MapFS{"a.txt": {Data: []byte("x"), ModTime: time.Unix(1700000000, 0)}}
	if mod, err := asset.FromFS(stamped).LastModified(ctx, "a.txt"); err != nil || !mod.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("LastModified = %v (err %v), want the fixture time", mod, err)
	}

	if _, err := src.Size(ctx, "assets"); err == nil {
		t.Error("Size(directory) = nil error, want rejection")
	}

	if _, err := src.Reader(ctx, "assets"); err == nil {
		t.Error("Reader(directory) = nil error, want rejection")
	}
}

func TestSource_diskBackedServesManifestAndFiles(t *testing.T) {
	root, err := filepath.Abs("testdata/dist")
	if err != nil {
		t.Fatalf("abs testdata/dist: %v", err)
	}

	d, err := local.New(local.Options{Root: root})
	if err != nil {
		t.Fatalf("local.New: %v", err)
	}

	a, err := asset.New(asset.Options{Source: d, ManifestPath: "manifest.json", Immutable: true})
	if err != nil {
		t.Fatalf("New with disk.Disk: %v", err)
	}

	if got := a.URL("src/app.js"); got != "/assets/assets/app-4f2c1a.js" {
		t.Errorf("URL with disk source = %q, want manifest resolution", got)
	}

	rec := get(t, a, a.URL("src/app.js"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `console.log("app")`) {
		t.Fatalf("GET disk-backed asset = %d %.80q", rec.Code, rec.Body.String())
	}

	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("Cache-Control = %q, want immutable", cc)
	}

	if rec := get(t, a, "/assets/assets"); rec.Code != http.StatusNotFound {
		t.Errorf("disk-backed directory = %d, want 404", rec.Code)
	}
}

func TestNormalizePrefix_canonicalizesTheURLPrefix(t *testing.T) {
	cases := map[string]string{
		"":            "/assets/",
		"static":      "/static/",
		"/static":     "/static/",
		"static/":     "/static/",
		"/static/":    "/static/",
		"/static/app": "/static/app/",
	}

	for input, want := range cases {
		if got := asset.NormalizePrefix(input); got != want {
			t.Errorf("NormalizePrefix(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestResolvePrefix_prefersTheSetThenExplicitThenDefault(t *testing.T) {
	set, err := asset.New(asset.Options{Source: distSource(t), Prefix: "/set/"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	cases := []struct {
		name     string
		set      *asset.Assets
		explicit string
		want     string
	}{
		{name: "set wins", set: set, explicit: "/explicit/", want: "/set/"},
		{name: "explicit wins", explicit: "explicit", want: "/explicit/"},
		{name: "default", want: asset.DefaultPrefix},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := asset.ResolvePrefix(tc.set, tc.explicit); got != tc.want {
				t.Errorf("ResolvePrefix = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestURLFunc_usesTheSetManifestOrTheResolvedPrefix(t *testing.T) {
	set, err := asset.New(asset.Options{
		Source:       distSource(t),
		ManifestPath: "manifest.json",
		Prefix:       "/set/",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if got := asset.URLFunc(set, "/ignored/")("src/app.js"); got != "/set/assets/app-4f2c1a.js" {
		t.Errorf("URLFunc(set) = %q, want manifest resolution under the set prefix", got)
	}

	if got := asset.URLFunc(nil, "/static/")("/css/app.css"); got != "/static/css/app.css" {
		t.Errorf("URLFunc(nil, explicit) = %q, want /static/css/app.css", got)
	}

	if got := asset.URLFunc(nil, "")("css/app.css"); got != "/assets/css/app.css" {
		t.Errorf("URLFunc(nil, default) = %q, want /assets/css/app.css", got)
	}
}

func TestURL_resolvesViteManifestEntries(t *testing.T) {
	a, err := asset.New(asset.Options{Source: distSource(t), ManifestPath: "manifest.json"})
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
	a, err := asset.New(asset.Options{Source: distSource(t)})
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

func TestURL_appliesURLBaseDeterministically(t *testing.T) {
	cases := []struct {
		name     string
		base     string
		manifest bool
		asset    string
		want     string
	}{
		{
			name:     "CDN base with trailing slash",
			base:     "https://cdn.example.com/",
			manifest: true,
			asset:    "src/app.js",
			want:     "https://cdn.example.com/assets/assets/app-4f2c1a.js",
		},
		{
			name:     "CDN base without trailing slash",
			base:     "https://cdn.example.com",
			manifest: true,
			asset:    "src/app.js",
			want:     "https://cdn.example.com/assets/assets/app-4f2c1a.js",
		},
		{
			name:     "base with a path prefix",
			base:     "https://static.example.com/site/",
			manifest: false,
			asset:    "assets/plain.js",
			want:     "https://static.example.com/site/assets/assets/plain.js",
		},
		{
			name:     "no base stays root-relative",
			base:     "",
			manifest: false,
			asset:    "assets/plain.js",
			want:     "/assets/assets/plain.js",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := asset.Options{Source: distSource(t), URLBase: tc.base}
			if tc.manifest {
				opts.ManifestPath = "manifest.json"
			}

			a, err := asset.New(opts)
			if err != nil {
				t.Fatalf("New: %v", err)
			}

			if got := a.URL(tc.asset); got != tc.want {
				t.Errorf("URL(%q) = %q, want %q", tc.asset, got, tc.want)
			}

			if a.Prefix() != "/assets/" {
				t.Errorf("Prefix() = %q, want /assets/ (URLBase must not change it)", a.Prefix())
			}
		})
	}
}

func TestURL_manifestDropsEmptyFilesAndSurfacesMalformedJSON(t *testing.T) {
	tree := fstest.MapFS{
		"manifest.json": {
			Data: []byte(`{
				"src/app.js": {"file": ""},
				"src/theme.css": {"file": "assets/theme.css"}
			}`),
		},
		"assets/theme.css": {Data: []byte("body{}\n")},
	}

	a, err := asset.New(asset.Options{Source: asset.FromFS(tree), ManifestPath: "manifest.json"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if got := a.URL("src/app.js"); got != "/assets/src/app.js" {
		t.Errorf("URL(empty manifest file) = %q, want passthrough", got)
	}

	if got := a.URL("src/theme.css"); got != "/assets/assets/theme.css" {
		t.Errorf("URL(manifest entry) = %q", got)
	}

	bad := fstest.MapFS{"manifest.json": {Data: []byte(`{`)}}

	if _, err := asset.New(asset.Options{Source: asset.FromFS(bad), ManifestPath: "manifest.json"}); err == nil {
		t.Error("New with malformed manifest = nil error, want rejection")
	}
}

func TestAssets_WithFallbackPrefersThePrimarySourceAndKeepsConfiguration(t *testing.T) {
	primary := fstest.MapFS{
		"manifest.json": {Data: []byte(`{"src/app.js": {"file": "app.js"}}`)},
		"app.js":        {Data: []byte("project app")},
		"shared.css":    {Data: []byte("project css")},
	}
	fallback := fstest.MapFS{
		"shared.css": {Data: []byte("theme css")},
		"theme.css":  {Data: []byte("theme only")},
	}

	a, err := asset.New(asset.Options{
		Source:       asset.FromFS(primary),
		ManifestPath: "manifest.json",
		Prefix:       "/static/",
		URLBase:      "https://cdn.example.com/",
		Immutable:    true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	merged := a.WithFallback(asset.FromFS(fallback))

	// The primary layer wins for names it carries...
	if got := get(t, merged, "/static/shared.css").Body.String(); got != "project css" {
		t.Errorf("GET shared.css = %q, want the primary copy", got)
	}

	// ...and the fallback fills the names it does not.
	if got := get(t, merged, "/static/theme.css").Body.String(); got != "theme only" {
		t.Errorf("GET theme.css = %q, want the fallback copy", got)
	}

	// Prefix, URLBase, manifest resolution and cache policy survive the
	// overlay: a fallback must not quietly reset a configured set.
	if got, want := merged.URL("src/app.js"), "https://cdn.example.com/static/app.js"; got != want {
		t.Errorf("URL(src/app.js) = %q, want %q", got, want)
	}

	if cc := get(t, merged, "/static/theme.css").Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("Cache-Control = %q, want the primary set's immutable policy", cc)
	}

	// The receiver is not modified: without the fallback its own misses stay
	// misses.
	if rec := get(t, a, "/static/theme.css"); rec.Code != http.StatusNotFound {
		t.Errorf("GET theme.css without the fallback = %d, want 404", rec.Code)
	}

	// A nil fallback leaves the set unchanged.
	if got := a.WithFallback(nil); got != a {
		t.Error("WithFallback(nil) = a new set, want the receiver")
	}
}

func TestHandler_servesFilesWithCacheBehavior(t *testing.T) {
	prod, _ := asset.New(asset.Options{Source: distSource(t), Immutable: true})
	dev, _ := asset.New(asset.Options{Source: distSource(t)})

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

func TestHandler_servesWebManifestWithManifestJSONContentType(t *testing.T) {
	tree := fstest.MapFS{
		"manifest.webmanifest": {Data: []byte(`{"name":"hex"}`)},
	}

	a, err := asset.New(asset.Options{Source: asset.FromFS(tree)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	rec := get(t, a, "/assets/manifest.webmanifest")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET manifest.webmanifest = %d, want 200", rec.Code)
	}

	if ct := rec.Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("Content-Type = %q, want application/manifest+json", ct)
	}
}

func TestHandler_headAndUnknownAndTraversal(t *testing.T) {
	a, _ := asset.New(asset.Options{Source: distSource(t)})

	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/assets/assets/plain.js", nil))

	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("HEAD = %d with %d body bytes, want 200 and empty", rec.Code, rec.Body.Len())
	}

	if rec := get(t, a, "/assets/nope.js"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown asset = %d, want 404", rec.Code)
	}

	if rec := get(t, a, "/assets/assets"); rec.Code != http.StatusNotFound {
		t.Errorf("directory = %d, want 404", rec.Code)
	}

	if rec := get(t, a, "/assets/../../secret"); rec.Code != http.StatusNotFound {
		t.Errorf("traversal = %d, want 404", rec.Code)
	}
}

func TestNew_validatesAndNormalizes(t *testing.T) {
	if _, err := asset.New(asset.Options{}); err == nil {
		t.Error("New without Source = nil error, want rejection")
	}

	if _, err := asset.New(asset.Options{Source: asset.FromFS(nil)}); err == nil {
		t.Error("New with nil FromFS Source = nil error, want rejection")
	}

	a, err := asset.New(asset.Options{Source: distSource(t), Prefix: "static"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if a.Prefix() != "/static/" {
		t.Errorf("Prefix() = %q, want /static/", a.Prefix())
	}

	if _, err := asset.New(asset.Options{Source: distSource(t), ManifestPath: "missing.json"}); err == nil {
		t.Error("New with missing manifest = nil error, want rejection")
	}
}
