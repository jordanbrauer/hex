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
	"github.com/jordanbrauer/hex/content"
	"github.com/jordanbrauer/hex/content/provider"
)

//go:embed testdata
var testdataFS embed.FS

func contentFS(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testdataFS, "testdata/content")
	if err != nil {
		t.Fatalf("sub testdata/content: %v", err)
	}

	return sub
}

func TestProvider_bindsALoaderOverTheSuppliedSource(t *testing.T) {
	kernel := hex.New()

	err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs()}},
		&provider.Provider{Source: contentFS(t)},
	)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	ld, err := container.Make[*content.Loader](kernel, "content")
	if err != nil {
		t.Fatalf("Make(content): %v", err)
	}

	pages, err := ld.Load(context.Background())
	if err != nil {
		t.Fatalf("Load via provided loader: %v", err)
	}

	if len(pages) != 1 || pages[0].Meta["title"] != "Provided" {
		t.Fatalf("pages = %+v, want the one provided.md fixture", pages)
	}

	// The embedded config defaults enable GFM + typographer + highlight;
	// a task list only renders its checkbox input under GFM.
	if !strings.Contains(string(pages[0].HTML), `type="checkbox"`) {
		t.Errorf("GFM task list not rendered — embedded defaults not applied: %.200q", pages[0].HTML)
	}
}

func TestProvider_requiresSource(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{provider.Configs()}},
		&provider.Provider{},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "Source is required") {
		t.Fatalf("Bootstrap without Source = %v, want Source-required error", err)
	}
}
