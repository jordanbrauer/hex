package model_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/model"
)

func TestDefine_reflectsWithoutDescriptorAndCachesSchema(t *testing.T) {
	def := model.Define[Minimal]()

	if def.Type() != reflect.TypeFor[Minimal]() {
		t.Errorf("Type = %s, want Minimal", def.Type())
	}

	if def.Name() != "Minimal" {
		t.Errorf("Name = %q, want Minimal", def.Name())
	}

	first, err := def.Schema()
	if err != nil {
		t.Fatalf("first Schema: %v", err)
	}

	second, err := def.Schema()
	if err != nil {
		t.Fatalf("second Schema: %v", err)
	}

	if first != second {
		t.Error("Definition.Schema did not cache the schema")
	}

	primary, ok := first.Primary()
	if !ok || primary.Name != "id" {
		t.Errorf("primary = %+v, %v", primary, ok)
	}

	if first.Table() != "minimals" {
		t.Errorf("Table = %q, want minimals", first.Table())
	}
}

func TestCatalog_registersModelsAndPreservesOrder(t *testing.T) {
	first, err := model.NewCatalog(model.Define[Widget](), model.Define[Customer]())
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	if first.Len() != 2 {
		t.Fatalf("Len = %d, want 2", first.Len())
	}

	models := first.Models()
	if len(models) != 2 || models[0].Name() != "Widget" || models[1].Name() != "Customer" {
		t.Fatalf("Models order = %+v", models)
	}

	widget, ok := first.Schema(reflect.TypeFor[Widget]())
	if !ok || widget.Name() != "Widget" {
		t.Errorf("Schema(Widget) = %+v, %v", widget, ok)
	}

	customer, ok := first.SchemaByName("Customer")
	if !ok || customer.Type() != reflect.TypeFor[Customer]() {
		t.Errorf("SchemaByName(Customer) = %+v, %v", customer, ok)
	}

	if err := first.Register(model.Define[Minimal]()); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if first.Len() != 3 {
		t.Errorf("Len after Register = %d, want 3", first.Len())
	}
}

func TestCatalog_registrationIsAtomic(t *testing.T) {
	catalog, err := model.NewCatalog(model.Define[Minimal]())
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	err = catalog.Register(model.Define[Owner](), model.Define[BadNoPrimary]())
	if err == nil {
		t.Fatal("expected bad model registration to fail")
	}

	if catalog.Len() != 1 {
		t.Errorf("partial registration committed: Len = %d, want 1", catalog.Len())
	}

	if _, ok := catalog.SchemaByName("Owner"); ok {
		t.Error("valid model before failing model was committed")
	}
}

func TestCatalog_rejectsDuplicateName(t *testing.T) {
	catalog, err := model.NewCatalog(model.Define[Minimal]())
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	if err := catalog.Register(model.Define[Minimal]()); err == nil ||
		!strings.Contains(err.Error(), "already registered") {
		t.Fatalf("duplicate registration error = %v", err)
	}
}
