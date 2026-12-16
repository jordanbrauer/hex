package model_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/model"
)

func TestReflectSchema_capturesFieldsInDeclarationOrder(t *testing.T) {
	schema := mustSchema(t, model.Define[Widget]())

	if schema.Name() != "Widget" {
		t.Errorf("Name = %q, want Widget", schema.Name())
	}

	if schema.Table() != "widgets" || schema.Collection() != "widgets" {
		t.Errorf("Table/Collection = %q/%q, want widgets/widgets", schema.Table(), schema.Collection())
	}

	wantOrder := []string{
		"id", "name", "price_cents", "status", "secret", "computed", "cache",
		"meta", "customer_id", "customer", "items", "tags", "created_at",
		"updated_at", "display_name", "blob", "note", "priority", "quantity",
	}

	fields := schema.Fields()
	if len(fields) != len(wantOrder) {
		t.Fatalf("len(Fields) = %d, want %d", len(fields), len(wantOrder))
	}

	for i, want := range wantOrder {
		if fields[i].Name != want {
			t.Errorf("field %d name = %q, want %q", i, fields[i].Name, want)
		}
	}

	primary, ok := schema.Primary()
	if !ok || primary.GoName != "ID" || !primary.Primary || primary.Type != reflect.TypeFor[string]() {
		t.Errorf("Primary = %+v (ok=%v), want ID string", primary, ok)
	}

	if _, ok := schema.Field("id"); !ok {
		t.Error("Field(\"id\") not found")
	}

	if _, ok := schema.GoField("CustomerID"); !ok {
		t.Error("GoField(\"CustomerID\") not found")
	}
}

func TestReflectSchema_capturesKindAndTransientMetadata(t *testing.T) {
	schema := mustSchema(t, model.Define[Widget]())

	kinds := []struct {
		name      string
		persisted bool
		transient bool
		nullable  bool
		goType    reflect.Type
	}{
		{"price_cents", true, false, false, reflect.TypeFor[int]()},
		{"status", true, false, false, reflect.TypeFor[Status]()},
		{"created_at", true, false, false, reflect.TypeFor[time.Time]()},
		{"blob", true, false, false, reflect.TypeFor[[]byte]()},
		{"note", true, false, true, reflect.TypeFor[*string]()},
		{"priority", true, false, false, reflect.TypeFor[Priority]()},
		{"quantity", true, false, false, reflect.TypeFor[uint32]()},
		{"computed", false, true, false, reflect.TypeFor[string]()},
		{"cache", false, true, false, reflect.TypeFor[[]string]()},
		{"meta", false, true, false, reflect.TypeFor[map[string]any]()},
	}

	for _, tc := range kinds {
		t.Run(tc.name, func(t *testing.T) {
			field := mustField(t, schema, tc.name)
			if field.Persisted != tc.persisted || field.Transient != tc.transient ||
				field.Nullable != tc.nullable || field.Type != tc.goType {
				t.Errorf("field metadata = %+v, want persisted=%v transient=%v nullable=%v type=%s",
					field, tc.persisted, tc.transient, tc.nullable, tc.goType)
			}
		})
	}

	created := mustField(t, schema, "created_at")
	if !created.Readonly {
		t.Errorf("created_at = %+v, want readonly", created)
	}

	computed := mustField(t, schema, "computed")
	if !computed.HTTPX.Visible || computed.HTTPX.Name != "computed" {
		t.Errorf("computed HTTPX = %+v", computed.HTTPX)
	}
}

func TestReflectSchema_capturesSurfaceMappings(t *testing.T) {
	schema := mustSchema(t, model.Define[Widget]())

	secret := mustField(t, schema, "secret")
	if !secret.Persisted {
		t.Error("secret should remain persisted")
	}

	if secret.HTTPX.Visible || secret.Lua.Visible || secret.CLI.Visible {
		t.Errorf("secret surface visibility = %+v %+v %+v, want hidden on HTTP/Lua/CLI",
			secret.HTTPX, secret.Lua, secret.CLI)
	}

	if secret.HTTPX.Name != "" || secret.Lua.Name != "" || secret.CLI.Name != "" {
		t.Errorf("hidden surface names should be empty: %+v %+v %+v", secret.HTTPX, secret.Lua, secret.CLI)
	}

	if !secret.DB.Visible || secret.DB.Name != "secret_col" {
		t.Errorf("secret DB = %+v, want secret_col", secret.DB)
	}

	display := mustField(t, schema, "display_name")
	if display.DB.Name != "display_name" || display.HTTPX.Name != "display_name" {
		t.Errorf("display_name mappings = DB %+v HTTPX %+v", display.DB, display.HTTPX)
	}

	if strings.Contains(display.HTTPX.Name, "json") {
		t.Errorf("json tag leaked into httpx name: %q", display.HTTPX.Name)
	}
}

func TestReflectSchema_capturesRelationMetadata(t *testing.T) {
	schema := mustSchema(t, model.Define[Widget]())

	cases := []struct {
		field  string
		kind   model.RelationKind
		key    string
		pivot  string
		target reflect.Type
		name   string
	}{
		{"customer", model.BelongsTo, "customer_id", "", reflect.TypeFor[Customer](), "customer"},
		{"items", model.HasMany, "widget_id", "", reflect.TypeFor[Item](), "item"},
		{"tags", model.ManyToMany, "", "widget_tag", reflect.TypeFor[Tag](), "tag"},
	}

	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			field := mustField(t, schema, tc.field)
			if field.Persisted {
				t.Error("relation field should not be marked persisted as a value")
			}

			if field.Relation == nil {
				t.Fatal("relation metadata is nil")
			}

			relation := field.Relation
			if relation.Kind != tc.kind || relation.Key != tc.key || relation.Pivot != tc.pivot ||
				relation.Target != tc.target || relation.TargetName != tc.name {
				t.Errorf("relation = %+v, want kind=%s key=%q pivot=%q target=%s name=%s",
					relation, tc.kind, tc.key, tc.pivot, tc.target, tc.name)
			}
		})
	}

	if got := len(schema.Relations()); got != 3 {
		t.Fatalf("len(Relations) = %d, want 3", got)
	}
}

func TestModelSchema_accessorsReturnImmutableCopies(t *testing.T) {
	schema := mustSchema(t, model.Define[Widget]())

	fields := schema.Fields()
	fields[0].Name = "mutated"
	fields[0].Path[0] = 99
	fields[11].Relation.Pivot = "mutated_pivot"
	fields[1].Validation.Rules[0].Name = "mutated"
	fields[5].HTTPX.Name = "mutated"

	again := schema.Fields()
	if again[0].Name != "id" || again[1].Validation.Rules[0].Name != "required" {
		t.Errorf("schema mutated through Fields result: %+v", again[:2])
	}

	if again[11].Relation.Pivot != "widget_tag" {
		t.Errorf("relation mutated: %+v", again[11].Relation)
	}

	if again[5].HTTPX.Name != "computed" {
		t.Errorf("surface mutated: %+v", again[5].HTTPX)
	}

	customer := mustField(t, schema, "customer")
	customer.Relation.Key = "mutated_key"
	if fresh := mustField(t, schema, "customer"); fresh.Relation.Key != "customer_id" {
		t.Errorf("relation mutated through Field result: %+v", fresh.Relation)
	}
}

func TestReflectSchema_flattensEmbeddedFieldsInDeclarationOrder(t *testing.T) {
	schema := mustSchema(t, model.Define[EmbeddedRecord]())

	wantNames := []string{"id", "created_by", "created_at", "updated_at", "label"}
	wantPaths := [][]int{{0}, {1, 0}, {2, 0}, {2, 1}, {3}}

	fields := schema.Fields()
	if len(fields) != len(wantNames) {
		t.Fatalf("len(Fields) = %d, want %d", len(fields), len(wantNames))
	}

	for i := range fields {
		if fields[i].Name != wantNames[i] {
			t.Errorf("field %d name = %q, want %q", i, fields[i].Name, wantNames[i])
		}

		if !reflect.DeepEqual(fields[i].Path, wantPaths[i]) {
			t.Errorf("field %s path = %v, want %v", fields[i].Name, fields[i].Path, wantPaths[i])
		}
	}
}

func TestSchemaCache_cachesByReflectType(t *testing.T) {
	cache := model.NewSchemaCache()

	first, err := cache.Schema(reflect.TypeFor[Widget]())
	if err != nil {
		t.Fatalf("first Schema: %v", err)
	}

	second, err := cache.Schema(reflect.TypeFor[Widget]())
	if err != nil {
		t.Fatalf("second Schema: %v", err)
	}

	if first != second {
		t.Error("schema was reflected again instead of returning the cached pointer")
	}

	other, err := cache.Schema(reflect.TypeFor[Customer]())
	if err != nil {
		t.Fatalf("other Schema: %v", err)
	}

	if other == first {
		t.Error("different types shared one schema pointer")
	}
}

func TestSchemaCache_cachesBuildErrors(t *testing.T) {
	cache := model.NewSchemaCache()
	typ := reflect.TypeFor[BadNoPrimary]()

	_, firstErr := cache.Schema(typ)
	_, secondErr := cache.Schema(typ)

	if firstErr == nil || secondErr == nil {
		t.Fatal("expected schema build error")
	}

	if firstErr != secondErr {
		t.Errorf("build error was not cached: %v vs %v", firstErr, secondErr)
	}
}

func TestReflectType_buildsWithOptions(t *testing.T) {
	schema, err := model.ReflectType(reflect.TypeFor[Minimal](), model.WithTable("custom_minimals"))
	if err != nil {
		t.Fatalf("ReflectType: %v", err)
	}

	if schema.Table() != "custom_minimals" {
		t.Errorf("Table = %q, want custom_minimals", schema.Table())
	}
}

func mustSchema(t *testing.T, def model.Definition) *model.ModelSchema {
	t.Helper()

	schema, err := def.Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	return schema
}

func mustField(t *testing.T, schema *model.ModelSchema, name string) model.Field {
	t.Helper()

	field, ok := schema.Field(name)
	if !ok {
		t.Fatalf("Field(%q) not found", name)
	}

	return field
}
