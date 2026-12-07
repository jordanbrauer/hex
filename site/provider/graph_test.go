package provider_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/site/build"
	"github.com/jordanbrauer/hex/site/render"
)

// TestProvider_graphRouteMatchesTheBuildArtifact pins the two serving paths
// together: for the same content, GET /api/graph returns exactly the bytes
// `hex site build` writes to graph.json.
func TestProvider_graphRouteMatchesTheBuildArtifact(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	out := filepath.Join(t.TempDir(), "dist")
	if err := build.Export(context.Background(), build.Options{
		Dir:      "testdata/content",
		Out:      out,
		ThemeDir: "testdata/theme",
	}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	artifact, err := os.ReadFile(filepath.Join(out, "graph.json")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("graph.json not built: %v", err)
	}

	rec := get(t, stub, "/api/graph")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/graph = %d, want %d", rec.Code, http.StatusOK)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("GET /api/graph Cache-Control = %q, want no-cache", cc)
	}

	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("GET /api/graph Content-Type = %q, want application/json", ct)
	}

	if !bytes.Equal(rec.Body.Bytes(), artifact) {
		t.Errorf("served graph and graph.json differ:\nserved: %s\nbuilt:  %s", rec.Body.Bytes(), artifact)
	}

	var payload struct {
		Nodes []struct {
			Slug string `json:"slug"`
		} `json:"nodes"`
		Links []struct {
			Source string `json:"source"`
			Target string `json:"target"`
		} `json:"links"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("graph payload is not valid JSON: %v", err)
	}

	if len(payload.Nodes) == 0 {
		t.Fatal("graph payload has no nodes")
	}

	if len(payload.Links) == 0 {
		t.Fatal("graph payload has no links")
	}

	// The provider-owned /stats route is a node on both paths (the theme
	// renders it) though it has no links of its own.
	found := false
	for _, node := range payload.Nodes {
		if node.Slug == render.StatsSlug {
			found = true
		}
	}

	if !found {
		t.Errorf("graph payload missing the %s node: %+v", render.StatsSlug, payload.Nodes)
	}
}

// TestProvider_statsRouteMatchesTheBuildArtifact pins AC1's "identical data":
// for the same content and theme, GET /stats renders the same stats body that
// `hex site build` writes to stats/index.html. The page chrome differs by
// design (served assets are hashed, site identity comes from config), so the
// comparison is the content region from the stats heading to the end of main.
func TestProvider_statsRouteMatchesTheBuildArtifact(t *testing.T) {
	stub, _, _ := boot(t, false, false)

	out := filepath.Join(t.TempDir(), "dist")
	if err := build.Export(context.Background(), build.Options{
		Dir:      "testdata/content",
		Out:      out,
		ThemeDir: "testdata/theme",
	}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	built, err := os.ReadFile(filepath.Join(out, "stats", "index.html")) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("stats/index.html not built: %v", err)
	}

	rec := get(t, stub, render.StatsSlug)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", render.StatsSlug, rec.Code)
	}

	want := statsBodyRegion(t, string(built))
	if got := statsBodyRegion(t, rec.Body.String()); got != want {
		t.Errorf("served stats data differs from the build artifact:\nserved: %s\nbuilt:  %s", got, want)
	}
}

// statsBodyRegion extracts the stats page's data section (heading through the
// end of main), excluding chrome that legitimately differs between served and
// static pages.
func statsBodyRegion(t *testing.T, page string) string {
	t.Helper()

	start := strings.Index(page, "<h1>Stats</h1>")
	end := strings.Index(page, "</main>")

	if start < 0 || end < start {
		t.Fatalf("page has no stats data region: %.300q", page)
	}

	return page[start:end]
}
