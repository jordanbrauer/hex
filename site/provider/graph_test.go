package provider_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/site/build"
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

	artifact, err := os.ReadFile(filepath.Join(out, "graph.json"))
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
}
