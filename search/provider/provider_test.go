package provider_test

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/search"
	"github.com/jordanbrauer/hex/search/provider"
)

//go:embed testdata
var testdataFS embed.FS

func boot(t *testing.T, sources ...fs.FS) (*hex.App, error) {
	t.Helper()

	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: sources},
		&provider.Provider{},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	return kernel, kernel.Bootstrap(context.Background())
}

func TestProvider_bindsAnOpenerThatOpensWorkingIndexes(t *testing.T) {
	kernel, err := boot(t, provider.Configs())
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	opener, err := container.Make[search.Opener](kernel, "search")
	if err != nil {
		t.Fatalf("Make(search): %v", err)
	}

	ix, err := opener.Open(context.Background(), search.Schema{
		Fields: []search.Field{{Name: "title"}, {Name: "body"}},
	})
	if err != nil {
		t.Fatalf("Open index: %v", err)
	}

	defer func() { _ = ix.Close() }()

	if err := ix.Add(context.Background(), search.Document{
		ID:     "a",
		Fields: map[string]string{"title": "hello", "body": "searchable words"},
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	res, err := ix.Search(context.Background(), search.Query{Text: "searchable"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if res.Total != 1 {
		t.Errorf("Total = %d, want 1 (default sqlite driver, in-memory path)", res.Total)
	}
}

func TestProvider_memoryDriverIsSelectableByConfig(t *testing.T) {
	src, err := fs.Sub(testdataFS, "testdata/memory")
	if err != nil {
		t.Fatalf("sub testdata: %v", err)
	}

	kernel, err := boot(t, src)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	opener, err := container.Make[search.Opener](kernel, "search")
	if err != nil {
		t.Fatalf("Make(search): %v", err)
	}

	// The memory driver rejects Raw queries — an easy way to observe
	// which driver the config selected.
	ix, err := opener.Open(context.Background(), search.Schema{Fields: []search.Field{{Name: "body"}}})
	if err != nil {
		t.Fatalf("Open index: %v", err)
	}

	defer func() { _ = ix.Close() }()

	if _, err := ix.Search(context.Background(), search.Query{Raw: "x"}); err == nil ||
		!strings.Contains(err.Error(), "search/memory") {
		t.Errorf("Raw search = %v, want the memory driver's rejection (driver not selected from config?)", err)
	}
}

func TestProvider_unknownDriverFailsTheBoot(t *testing.T) {
	src, err := fs.Sub(testdataFS, "testdata/bogus")
	if err != nil {
		t.Fatalf("sub testdata: %v", err)
	}

	_, err = boot(t, src)
	if err == nil || !strings.Contains(err.Error(), "unknown driver") {
		t.Fatalf("Bootstrap with bogus driver = %v, want unknown-driver error", err)
	}
}
