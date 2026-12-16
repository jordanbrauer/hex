package model_test

import (
	"embed"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/jordanbrauer/hex/model"
)

//go:embed testdata/naming.json
var namingTestdata embed.FS

func TestNaming_pluralSnakeCaseTablesFromFixture(t *testing.T) {
	raw, err := namingTestdata.ReadFile("testdata/naming.json")
	if err != nil {
		t.Fatalf("read naming fixture: %v", err)
	}

	var fixture struct {
		Tables []struct {
			Type  string `json:"type"`
			Table string `json:"table"`
		} `json:"tables"`
	}

	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode naming fixture: %v", err)
	}

	types := map[string]reflect.Type{
		"NamingWidget":   reflect.TypeFor[NamingWidget](),
		"NamingBlogPost": reflect.TypeFor[NamingBlogPost](),
		"NamingCategory": reflect.TypeFor[NamingCategory](),
		"NamingPerson":   reflect.TypeFor[NamingPerson](),
		"NamingPolicy":   reflect.TypeFor[NamingPolicy](),
	}

	for _, tc := range fixture.Tables {
		t.Run(tc.Type, func(t *testing.T) {
			typ, ok := types[tc.Type]
			if !ok {
				t.Fatalf("fixture references unknown test type %q", tc.Type)
			}

			schema, err := model.ReflectType(typ)
			if err != nil {
				t.Fatalf("ReflectType: %v", err)
			}

			if schema.Table() != tc.Table {
				t.Errorf("Table = %q, want %q", schema.Table(), tc.Table)
			}

			if schema.Collection() != tc.Table {
				t.Errorf("Collection = %q, want %q", schema.Collection(), tc.Table)
			}
		})
	}
}

func TestNaming_defaultRelationsAndPivots(t *testing.T) {
	taskSchema, err := model.Define[Task]().Schema()
	if err != nil {
		t.Fatalf("Task schema: %v", err)
	}

	owner := mustField(t, taskSchema, "owner").Relation
	if owner == nil || owner.Key != "owner_id" {
		t.Errorf("belongs_to default key = %+v, want owner_id", owner)
	}

	projectSchema, err := model.Define[Project]().Schema()
	if err != nil {
		t.Fatalf("Project schema: %v", err)
	}

	tasks := mustField(t, projectSchema, "tasks").Relation
	if tasks == nil || tasks.Key != "project_id" {
		t.Errorf("has_many default key = %+v, want project_id", tasks)
	}
}

func TestNaming_singularAlphabeticalPivotsFromFixture(t *testing.T) {
	raw, err := namingTestdata.ReadFile("testdata/naming.json")
	if err != nil {
		t.Fatalf("read naming fixture: %v", err)
	}

	var fixture struct {
		Pivots []struct {
			Left  string `json:"left"`
			Right string `json:"right"`
			Pivot string `json:"pivot"`
		} `json:"pivots"`
	}

	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode naming fixture: %v", err)
	}

	relations := map[string]struct {
		typ   reflect.Type
		field string
	}{
		"Role+User": {reflect.TypeFor[Role](), "users"},
		"Post+Tag":  {reflect.TypeFor[Post](), "tags"},
	}

	for _, tc := range fixture.Pivots {
		key := tc.Left + "+" + tc.Right

		t.Run(key, func(t *testing.T) {
			entry, ok := relations[key]
			if !ok {
				t.Fatalf("fixture references unknown relation pair %q", key)
			}

			schema, err := model.ReflectType(entry.typ)
			if err != nil {
				t.Fatalf("schema: %v", err)
			}

			relation := mustField(t, schema, entry.field).Relation
			if relation == nil || relation.Pivot != tc.Pivot {
				t.Errorf("pivot = %+v, want %q", relation, tc.Pivot)
			}
		})
	}
}

func TestNaming_explicitPivotAndModelOverrides(t *testing.T) {
	legacy, err := model.Define[LegacyPost]().Schema()
	if err != nil {
		t.Fatalf("LegacyPost schema: %v", err)
	}

	if got := mustField(t, legacy, "labels").Relation.Pivot; got != "legacy_post_tags" {
		t.Errorf("explicit pivot = %q, want legacy_post_tags", got)
	}

	schema, err := model.Define[Minimal](
		model.WithTable("custom_minimal_records"),
		model.WithCollection("custom_minimal_items"),
	).Schema()
	if err != nil {
		t.Fatalf("Minimal schema: %v", err)
	}

	if schema.Table() != "custom_minimal_records" {
		t.Errorf("Table = %q", schema.Table())
	}

	if schema.Collection() != "custom_minimal_items" {
		t.Errorf("Collection = %q", schema.Collection())
	}
}
