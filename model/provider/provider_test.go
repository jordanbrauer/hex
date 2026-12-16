package provider_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/model"
	modelprovider "github.com/jordanbrauer/hex/model/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
)

type Widget struct {
	ID   string `model:"primary"`
	Name string
}

type Customer struct {
	ID string `model:"primary"`
}

type PluginRecord struct {
	ID string `model:"primary"`
}

type BrokenModel struct {
	Name string
}

func TestProvider_registersCatalogAndModels(t *testing.T) {
	kernel := hex.New()
	p := &modelprovider.Provider{
		Models: []model.Definition{
			model.Define[Widget](),
			model.Define[Customer](),
		},
	}

	if err := kernel.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	catalog, err := container.Make[*model.Catalog](kernel, modelprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make(%s): %v", modelprovider.DefaultBinding, err)
	}

	if catalog != p.Catalog() {
		t.Error("container binding and Provider.Catalog() are different catalogs")
	}

	if catalog.Len() != 2 {
		t.Fatalf("catalog Len = %d, want 2", catalog.Len())
	}

	if _, ok := catalog.Schema(reflect.TypeFor[Widget]()); !ok {
		t.Error("Widget missing from catalog")
	}

	if _, ok := catalog.SchemaByName("Customer"); !ok {
		t.Error("Customer missing from catalog")
	}
}

func TestProvider_honoursCustomBinding(t *testing.T) {
	kernel := hex.New()
	p := &modelprovider.Provider{
		Binding: "domain_models",
		Models:  []model.Definition{model.Define[Widget]()},
	}

	if err := kernel.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if _, err := container.Make[*model.Catalog](kernel, "domain_models"); err != nil {
		t.Fatalf("Make(domain_models): %v", err)
	}

	if _, err := container.Make[*model.Catalog](kernel, modelprovider.DefaultBinding); err == nil {
		t.Error("default binding was registered despite custom Binding")
	}
}

func TestProvider_invalidModelFailsBootstrap(t *testing.T) {
	kernel := hex.New()
	p := &modelprovider.Provider{Models: []model.Definition{model.Define[BrokenModel]()}}

	if err := kernel.Register(p); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "BrokenModel") {
		t.Fatalf("Bootstrap error = %v, want BrokenModel schema error", err)
	}

	if p.Catalog() != nil {
		t.Error("catalog was built despite invalid model")
	}
}

func TestContribution_appendsModelsRegardlessOfRegistrationOrder(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(
		modelprovider.Contribute(model.Define[PluginRecord]()),
		&modelprovider.Provider{Models: []model.Definition{model.Define[Widget]()}},
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	catalog, err := container.Make[*model.Catalog](kernel, modelprovider.DefaultBinding)
	if err != nil {
		t.Fatalf("Make: %v", err)
	}

	if catalog.Len() != 2 {
		t.Fatalf("catalog Len = %d, want 2", catalog.Len())
	}

	if _, ok := catalog.Schema(reflect.TypeFor[PluginRecord]()); !ok {
		t.Error("contributed PluginRecord missing from catalog")
	}

	if _, ok := catalog.Schema(reflect.TypeFor[Widget]()); !ok {
		t.Error("app Widget missing from catalog")
	}
}

func TestContribution_supportsCustomBinding(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(
		&modelprovider.Provider{
			Binding: "plugin_models",
			Models:  []model.Definition{model.Define[Widget]()},
		},
		modelprovider.ContributeTo("plugin_models", model.Define[PluginRecord]()),
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	catalog, err := container.Make[*model.Catalog](kernel, "plugin_models")
	if err != nil {
		t.Fatalf("Make(plugin_models): %v", err)
	}

	if catalog.Len() != 2 {
		t.Fatalf("catalog Len = %d, want 2", catalog.Len())
	}
}

func TestContribution_missingCatalogFailsBoot(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(modelprovider.Contribute(model.Define[PluginRecord]())); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), `"models"`) {
		t.Fatalf("Bootstrap error = %v, want missing catalog binding", err)
	}
}

func TestContribution_invalidModelFailsBoot(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(
		&modelprovider.Provider{},
		modelprovider.Contribute(model.Define[BrokenModel]()),
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err := kernel.Bootstrap(context.Background())
	if err == nil || !strings.Contains(err.Error(), "BrokenModel") {
		t.Fatalf("Bootstrap error = %v, want BrokenModel schema error", err)
	}
}

var (
	_ hexprovider.Service = (*modelprovider.Provider)(nil)
	_ hexprovider.Service = (*modelprovider.Contribution)(nil)
)
