package modellua_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/model"
	modellua "github.com/jordanbrauer/hex/model/lua"
)

func newAdapter(t *testing.T, catalog *model.Catalog, opts modellua.Options) *modellua.Adapter {
	t.Helper()

	adapter, err := modellua.New(catalog, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return adapter
}

func TestAdapter_buildsValidDescriptorsWithRecordsAndSnakeCaseNames(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), publishOption(), echoOption(), pingOption())
	adapter := newAdapter(t, catalog, modellua.Options{})
	modules := adapter.Modules()

	if len(modules) != 1 {
		t.Fatalf("Modules len = %d, want 1", len(modules))
	}

	module := modules[0]
	if module.Name != "widgets" {
		t.Errorf("module.Name = %q, want widgets", module.Name)
	}

	if module.Short == "" || module.Long == "" {
		t.Error("module Short/Long are empty")
	}

	if module.StubDoc != "Type stub for the `widgets` Lua module installed by hex/model/lua/provider." {
		t.Errorf("module.StubDoc = %q", module.StubDoc)
	}

	if err := module.Validate(); err != nil {
		t.Fatalf("Module.Validate: %v", err)
	}

	if byModel, ok := adapter.Module("Widget"); !ok || byModel != module {
		t.Errorf("Module(Widget) = %v (ok=%v), want widgets", byModel, ok)
	}

	assertWidgetFunctions(t, module)
	assertWidgetRecords(t, module)
	assertCustomActionRecords(t, module)
}

func assertWidgetFunctions(t *testing.T, module *hexlua.Module) {
	t.Helper()

	funcs := functionsByName(module)
	wantFuncs := []string{"index", "show", "store", "update", "destroy", "publish", "echo", "ping"}
	if len(funcs) != len(wantFuncs) {
		t.Fatalf("functions = %v, want %v", functionNames(module), wantFuncs)
	}

	for _, name := range wantFuncs {
		if _, ok := funcs[name]; !ok {
			t.Errorf("missing function %q", name)
		}
	}

	assertFunction(t, funcs["index"], []paramSpec{{"query", "list_query", true}}, []string{"widget_page", "any"})
	assertFunction(t, funcs["show"], []paramSpec{{"widget_id", "string", false}, {"include", "{string}", true}}, []string{"widget", "any"})
	assertFunction(t, funcs["store"], []paramSpec{{"input", "widget_input", false}}, []string{"widget", "any"})
	assertFunction(t, funcs["update"], []paramSpec{
		{"widget_id", "string", false},
		{"input", "widget_update", false},
	}, []string{"widget", "any"})
	assertFunction(t, funcs["destroy"], []paramSpec{{"widget_id", "string", false}}, []string{"{string:any}", "any"})
	assertFunction(t, funcs["publish"], []paramSpec{{"input", "publish_input", false}}, []string{"publish_output", "any"})
	assertFunction(t, funcs["echo"], []paramSpec{{"value", "string", false}}, []string{"string", "any"})
	assertFunction(t, funcs["ping"], nil, []string{"{string:any}", "any"})

	if funcs["publish"].Doc != "Publish a widget" {
		t.Errorf("publish Doc = %q", funcs["publish"].Doc)
	}
}

func assertWidgetRecords(t *testing.T, module *hexlua.Module) {
	t.Helper()

	assertRecord(t, module, "widget", map[string]string{
		"widget_id":   "string",
		"name":        "string",
		"price_cents": "integer",
		"status":      "string",
		"computed":    "string",
		"created_at":  "string",
		"customer_id": "string",
		"customer":    "customer",
		"items":       "{item}",
		"label":       "string",
		"blob":        "string",
	})
	for _, hidden := range []string{"secret", "leak", "display_name_json"} {
		assertRecordAbsent(t, module, "widget", hidden)
	}

	assertRecord(t, module, "widget_input", map[string]string{
		"widget_id":   "string",
		"name":        "string",
		"price_cents": "integer",
		"status":      "string",
		"customer_id": "string",
		"label":       "string",
		"blob":        "string",
	})
	for _, hidden := range []string{"secret", "computed", "created_at", "customer", "items"} {
		assertRecordAbsent(t, module, "widget_input", hidden)
	}

	assertRecord(t, module, "widget_update", map[string]string{
		"name":        "string",
		"price_cents": "integer",
		"status":      "string",
		"customer_id": "string",
		"label":       "string",
		"blob":        "string",
	})
	assertRecordAbsent(t, module, "widget_update", "widget_id")
	assertRecord(t, module, "list_query", map[string]string{
		"limit":   "integer",
		"offset":  "integer",
		"filters": "{string:any}",
		"sorts":   "{string}",
		"include": "{string}",
	})
	assertRecord(t, module, "widget_page", map[string]string{
		"items":  "{widget}",
		"total":  "integer",
		"limit":  "integer",
		"offset": "integer",
	})
	assertRecord(t, module, "customer", map[string]string{"id": "string", "name": "string"})
	assertRecord(t, module, "item", map[string]string{"id": "string", "widget_id": "string"})
}

func assertCustomActionRecords(t *testing.T, module *hexlua.Module) {
	t.Helper()

	assertRecord(t, module, "publish_input", map[string]string{
		"id":         "string",
		"channel":    "string",
		"request_id": "string",
		"dry_run":    "boolean",
	})
	assertRecordAbsent(t, module, "publish_input", "secret")
	assertRecord(t, module, "publish_output", map[string]string{
		"id":         "string",
		"channel":    "string",
		"published":  "boolean",
		"request_id": "string",
		"dry_run":    "boolean",
	})
	assertRecordAbsent(t, module, "publish_output", "hidden")
	assertRecordAbsent(t, module, "publish_output", "hidden_leak")
}

func TestAdapter_filtersDisabledUnselectedAndCustomOnlyActions(t *testing.T) {
	t.Run("disabled model action is absent", testDisabledModelAction)
	t.Run("action whitelist filters functions and records", testActionWhitelist)
	t.Run("custom action with no defaults", testCustomActionWithNoDefaults)
	t.Run("model whitelist filters modules", testModelWhitelist)
	t.Run("custom action names are snake_case", testCustomActionSnakeCase)
}

func testDisabledModelAction(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.DisableActions(model.ActionDestroy))
	module := newAdapter(t, catalog, modellua.Options{}).Modules()[0]
	funcs := functionsByName(module)

	if _, ok := funcs["destroy"]; ok {
		t.Error("disabled destroy action registered")
	}

	if _, ok := funcs["show"]; !ok {
		t.Error("enabled show action missing")
	}
}

func testActionWhitelist(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), publishOption())
	module := newAdapter(t, catalog, modellua.Options{
		Actions: map[string][]string{"Widget": {"index", "publish"}},
	}).Modules()[0]
	funcs := functionsByName(module)

	if len(funcs) != 2 {
		t.Fatalf("functions = %v, want index + publish", functionNames(module))
	}

	if _, ok := funcs["index"]; !ok {
		t.Error("index action missing")
	}

	if _, ok := funcs["publish"]; !ok {
		t.Error("publish action missing")
	}

	recordNames := recordsByName(module)
	for _, name := range []string{"widget", "widget_page", "list_query", "publish_input", "publish_output"} {
		if _, ok := recordNames[name]; !ok {
			t.Errorf("missing selected record %q", name)
		}
	}

	if _, ok := recordNames["widget_input"]; ok {
		t.Error("unselected store record present")
	}
}

func testCustomActionWithNoDefaults(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.WithoutCRUD(), publishOption())
	module := newAdapter(t, catalog, modellua.Options{}).Modules()[0]
	funcs := functionsByName(module)

	if len(funcs) != 1 || funcs["publish"] == nil {
		t.Errorf("functions = %v, want only publish", functionNames(module))
	}
}

func testModelWhitelist(t *testing.T) {
	repo := newWidgetRepo()
	catalog, err := model.NewCatalog(
		model.Define[Widget](model.WithRepository(repo), publishOption()),
		model.Define[Customer](model.WithoutCRUD(), pingOption()),
	)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	adapter := newAdapter(t, catalog, modellua.Options{Models: []string{"Widget"}})
	modules := adapter.Modules()

	if len(modules) != 1 || modules[0].Name != "widgets" {
		t.Errorf("modules = %v, want only widgets", moduleNames(modules))
	}

	if _, ok := adapter.Module("Customer"); ok {
		t.Error("unselected model module present")
	}
}

func testCustomActionSnakeCase(t *testing.T) {
	catalog, err := model.NewCatalog(model.Define[Widget](
		model.WithRepository(newWidgetRepo()),
		model.WithoutCRUD(),
		model.WithAction(model.ActionSpec[struct{}, struct{}]{
			Name: "refreshCache",
			Handler: func(_ context.Context, _ struct{}) (struct{}, error) {
				return struct{}{}, nil
			},
		}),
	))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	module := newAdapter(t, catalog, modellua.Options{}).Modules()[0]
	if err := module.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	if _, ok := functionsByName(module)["refresh_cache"]; !ok {
		t.Errorf("functions = %v, want refresh_cache", functionNames(module))
	}
}

func TestNew_rejectsInvalidSelectionsAndDuplicateModules(t *testing.T) {
	repo := newWidgetRepo()

	t.Run("nil catalog", func(t *testing.T) {
		if _, err := modellua.New(nil, modellua.Options{}); err == nil {
			t.Error("nil catalog did not fail")
		}
	})

	t.Run("unknown model selection", func(t *testing.T) {
		catalog := newWidgetCatalog(t, repo)
		if _, err := modellua.New(catalog, modellua.Options{Models: []string{"Missing"}}); err == nil {
			t.Error("unknown model selection did not fail")
		}
	})

	t.Run("disabled action selection", func(t *testing.T) {
		catalog := newWidgetCatalog(t, repo, model.DisableActions(model.ActionDestroy))
		_, err := modellua.New(catalog, modellua.Options{
			Actions: map[string][]string{"Widget": {"destroy"}},
		})
		if err == nil || !strings.Contains(err.Error(), "not enabled") {
			t.Errorf("New error = %v, want not enabled", err)
		}
	})

	t.Run("duplicate module names", func(t *testing.T) {
		catalog, err := model.NewCatalog(
			model.Define[Widget](model.WithRepository(repo), model.WithCollection("things")),
			model.Define[Customer](model.WithoutCRUD(), model.WithCollection("things"), pingOption()),
		)
		if err != nil {
			t.Fatalf("NewCatalog: %v", err)
		}

		_, err = modellua.New(catalog, modellua.Options{})
		if err == nil || !strings.Contains(err.Error(), "module name") {
			t.Errorf("New error = %v, want duplicate module name", err)
		}
	})
}

func TestAdapter_installValidatesEnvironment(t *testing.T) {
	adapter := newAdapter(t, newWidgetCatalog(t, newWidgetRepo()), modellua.Options{})

	if err := adapter.Install(nil); err == nil {
		t.Error("Install(nil) did not fail")
	}

	var nilAdapter *modellua.Adapter
	if err := nilAdapter.Install(hexlua.New()); err == nil {
		t.Error("nil adapter Install did not fail")
	}
}

type paramSpec struct {
	name     string
	typ      string
	optional bool
}

func assertFunction(t *testing.T, fn *hexlua.Function, params []paramSpec, returns []string) {
	t.Helper()

	if fn == nil {
		t.Fatal("function is nil")
	}

	if len(fn.Params) != len(params) {
		t.Fatalf("%s params = %+v, want %+v", fn.Name, fn.Params, params)
	}

	for i, want := range params {
		got := fn.Params[i]
		if got.Name != want.name || got.Type != want.typ || got.Optional != want.optional {
			t.Errorf("%s param %d = %+v, want %+v", fn.Name, i, got, want)
		}
	}

	if !reflect.DeepEqual(fn.Returns, returns) {
		t.Errorf("%s returns = %v, want %v", fn.Name, fn.Returns, returns)
	}
}

func assertRecord(t *testing.T, module *hexlua.Module, name string, want map[string]string) {
	t.Helper()

	records := recordsByName(module)
	record, ok := records[name]
	if !ok {
		t.Fatalf("missing record %q; have %v", name, recordNames(module))
	}

	got := make(map[string]string, len(record.Fields))
	for _, field := range record.Fields {
		got[field.Name] = field.Type
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("record %s fields = %v, want %v", name, got, want)
	}
}

func assertRecordAbsent(t *testing.T, module *hexlua.Module, recordName, fieldName string) {
	t.Helper()

	record, ok := recordsByName(module)[recordName]
	if !ok {
		return
	}

	for _, field := range record.Fields {
		if field.Name == fieldName {
			t.Errorf("record %s includes unexpected field %q", recordName, fieldName)
		}
	}
}

func functionsByName(module *hexlua.Module) map[string]*hexlua.Function {
	out := make(map[string]*hexlua.Function)

	for _, fn := range module.Functions() {
		out[fn.Name] = fn
	}

	return out
}

func functionNames(module *hexlua.Module) []string {
	out := make([]string, 0)
	for _, fn := range module.Functions() {
		out = append(out, fn.Name)
	}

	return out
}

func recordsByName(module *hexlua.Module) map[string]*hexlua.Record {
	out := make(map[string]*hexlua.Record)

	for _, record := range module.Records() {
		out[record.Name] = record
	}

	return out
}

func recordNames(module *hexlua.Module) []string {
	out := make([]string, 0)
	for _, record := range module.Records() {
		out = append(out, record.Name)
	}

	return out
}

func moduleNames(modules []*hexlua.Module) []string {
	out := make([]string, 0, len(modules))
	for _, module := range modules {
		out = append(out, module.Name)
	}

	return out
}
