package model_test

import (
	"testing"

	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/validate"
)

func TestTags_surfaceDefaultsAndVisibility(t *testing.T) {
	schema, err := model.Define[EmbeddedRecord]().Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	field := mustField(t, schema, "created_by")
	for surface, mapping := range map[string]model.Surface{
		"httpx": field.HTTPX,
		"lua":   field.Lua,
		"cli":   field.CLI,
		"db":    field.DB,
	} {
		if !mapping.Visible || mapping.Name != "created_by" {
			t.Errorf("%s = %+v, want visible created_by", surface, mapping)
		}
	}
}

func TestTags_modelSkipHidesFieldFromModel(t *testing.T) {
	type SkipModel struct {
		ID       string `model:"primary"`
		Keep     string
		Hidden   string `model:"-" httpx:"hidden" validate:"required"`
		Readonly string `model:"immutable"`
	}

	schema, err := model.Define[SkipModel]().Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	if _, ok := schema.GoField("Hidden"); ok {
		t.Error("model:\"-\" field was included in schema")
	}

	if _, ok := schema.Field("hidden"); ok {
		t.Error("model:\"-\" field surface name was included in schema")
	}

	readonly, ok := schema.Field("readonly")
	if !ok || !readonly.Readonly {
		t.Errorf("immutable alias not recorded as readonly: %+v", readonly)
	}
}

func TestTags_validateRulesBuildZogSchema(t *testing.T) {
	schema, err := model.Define[Validated]().Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	email := mustField(t, schema, "email")
	wantRules := []model.ValidationRule{
		{Name: "required"},
		{Name: "min", Value: "5"},
		{Name: "email"},
	}

	if len(email.Validation.Rules) != len(wantRules) {
		t.Fatalf("email rules = %+v, want %+v", email.Validation.Rules, wantRules)
	}

	for i := range wantRules {
		if email.Validation.Rules[i] != wantRules[i] {
			t.Errorf("email rule %d = %+v, want %+v", i, email.Validation.Rules[i], wantRules[i])
		}
	}

	if email.Validation.Schema == nil {
		t.Fatal("email validation schema is nil")
	}

	status := mustField(t, schema, "status")
	if len(status.Validation.Rules) != 1 || status.Validation.Rules[0].Name != "oneof" ||
		status.Validation.Rules[0].Value != "draft published" {
		t.Errorf("status rules = %+v", status.Validation.Rules)
	}

	shape := schema.ValidationShape()
	if len(shape) != 4 {
		t.Fatalf("len(ValidationShape) = %d, want 4", len(shape))
	}

	validator := validate.Struct(shape)

	var out Validated

	issues := validator.Parse(map[string]any{
		"Email":    "alice@example.com",
		"Age":      30,
		"Status":   "draft",
		"Priority": 3,
	}, &out)
	if issues != nil {
		t.Fatalf("valid input rejected: %v", issues)
	}

	if out.Email != "alice@example.com" || out.Age != 30 || out.Status != Status("draft") || out.Priority != Priority(3) {
		t.Errorf("parsed model = %+v", out)
	}

	issues = validator.Parse(map[string]any{
		"Email":    "bad",
		"Age":      12,
		"Status":   "archived",
		"Priority": 9,
	}, &out)
	if len(issues) < 4 {
		t.Errorf("invalid input issues = %v, want at least one per invalid field", issues)
	}

	// Mutating the returned shape must not affect the schema.
	shape["Email"] = validate.String().Min(100)
	fresh := schema.ValidationShape()
	if len(fresh) != 4 {
		t.Errorf("ValidationShape not isolated: %v", fresh)
	}
}

func TestTags_validationShapeHandlesMultiWordAndNamedFields(t *testing.T) {
	schema := mustSchema(t, model.Define[Widget]())

	var out Widget

	issues := validate.Struct(schema.ValidationShape()).Parse(map[string]any{
		"Name":       "Widget",
		"PriceCents": 250,
		"Status":     "draft",
	}, &out)
	if issues != nil {
		t.Fatalf("valid Widget input rejected: %v", issues)
	}

	if out.Name != "Widget" || out.PriceCents != 250 || out.Status != Status("draft") {
		t.Errorf("parsed Widget = %+v", out)
	}

	issues = validate.Struct(schema.ValidationShape()).Parse(map[string]any{
		"Name":       "W",
		"PriceCents": -1,
		"Status":     "archived",
	}, &out)
	if len(issues) < 3 {
		t.Errorf("invalid Widget issues = %v, want at least 3", issues)
	}
}

func TestTags_validationShapeHandlesNullableFields(t *testing.T) {
	schema := mustSchema(t, model.Define[ValidatedPointer]())
	validator := validate.Struct(schema.ValidationShape())

	var valid ValidatedPointer

	issues := validator.Parse(map[string]any{
		"Nickname": "alice",
		"Label":    "primary",
	}, &valid)
	if issues != nil {
		t.Fatalf("valid nullable input rejected: %v", issues)
	}

	if valid.Nickname == nil || *valid.Nickname != "alice" || valid.Label == nil || *valid.Label != "primary" {
		t.Errorf("parsed nullable model = %+v", valid)
	}

	var invalid ValidatedPointer

	issues = validator.Parse(map[string]any{
		"Nickname": "x",
		"Label":    "y",
	}, &invalid)
	if len(issues) < 2 {
		t.Errorf("invalid nullable issues = %v, want at least 2", issues)
	}

	var missingLabel ValidatedPointer

	issues = validator.Parse(map[string]any{"Nickname": "alice"}, &missingLabel)
	if len(issues) == 0 {
		t.Error("missing required nullable field was accepted")
	}

	var optionalNickname ValidatedPointer

	issues = validator.Parse(map[string]any{"Label": "primary"}, &optionalNickname)
	if issues != nil {
		t.Fatalf("optional nullable field rejected: %v", issues)
	}

	if optionalNickname.Nickname != nil {
		t.Errorf("optional nickname = %v, want nil", optionalNickname.Nickname)
	}
}

func TestTags_serializationTagsAreNeverRead(t *testing.T) {
	type Serialized struct {
		ID   string `model:"primary" json:"identifier" yaml:"identifier" toml:"identifier"`
		Name string `json:"wrong_name" yaml:"wrong_name" toml:"wrong_name"`
	}

	schema, err := model.Define[Serialized]().Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	if _, ok := schema.Field("identifier"); ok {
		t.Error("json/yaml/toml tag changed the model field name")
	}

	name := mustField(t, schema, "name")
	if name.HTTPX.Name != "name" || name.Lua.Name != "name" || name.CLI.Name != "name" || name.DB.Name != "name" {
		t.Errorf("serialization tags leaked into surface names: %+v", name)
	}

	if field, ok := schema.GoField("Name"); !ok || field.Name != "name" {
		t.Errorf("Name field = %+v, %v", field, ok)
	}
}
