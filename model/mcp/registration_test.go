package modelmcp_test

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/model"
	modelmcp "github.com/jordanbrauer/hex/model/mcp"
)

func TestAdapter_registersModelActionsWithMetadataDerivedSchemas(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	tools := listTools(t, client)
	wantNames := []string{
		"widget_destroy",
		"widget_index",
		"widget_publish",
		"widget_show",
		"widget_store",
		"widget_update",
	}

	gotNames := make([]string, 0, len(tools))
	for name := range tools {
		gotNames = append(gotNames, name)
	}

	sort.Strings(gotNames)
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("tools = %v, want %v", gotNames, wantNames)
	}

	assertToolDescriptions(t, tools)
	assertIndexSchema(t, tools["widget_index"])
	assertShowSchema(t, tools["widget_show"])
	assertPrimarySchema(t, tools["widget_destroy"], "widget_id")
	assertStoreSchema(t, tools["widget_store"])
	assertUpdateSchema(t, tools["widget_update"])
	assertCustomSchema(t, tools["widget_publish"])
}

func assertToolDescriptions(t *testing.T, tools map[string]mcplib.Tool) {
	t.Helper()

	want := map[string]string{
		"widget_index":   "List widgets",
		"widget_show":    "Get a Widget",
		"widget_store":   "Create a Widget",
		"widget_update":  "Update a Widget",
		"widget_destroy": "Delete a Widget",
		"widget_publish": "Publish a widget",
	}

	for name, description := range want {
		if got := tools[name].Description; got != description {
			t.Errorf("%s description = %q, want %q", name, got, description)
		}
	}

	if ro := tools["widget_index"].Annotations.ReadOnlyHint; ro == nil || !*ro {
		t.Error("widget_index should carry readOnlyHint=true")
	}

	if ro := tools["widget_show"].Annotations.ReadOnlyHint; ro == nil || !*ro {
		t.Error("widget_show should carry readOnlyHint=true")
	}

	if d := tools["widget_destroy"].Annotations.DestructiveHint; d == nil || !*d {
		t.Error("widget_destroy should carry destructiveHint=true")
	}
}

func assertIndexSchema(t *testing.T, tool mcplib.Tool) {
	t.Helper()

	if tool.InputSchema.Type != "object" {
		t.Errorf("widget_index schema type = %q, want object", tool.InputSchema.Type)
	}

	props := tool.InputSchema.Properties
	for _, name := range []string{"limit", "offset"} {
		prop, ok := props[name].(map[string]any)
		if !ok || prop["type"] != "integer" {
			t.Errorf("widget_index property %s = %v, want integer", name, props[name])
		}
	}

	filters, ok := props["filters"].(map[string]any)
	if !ok || filters["type"] != "object" || filters["additionalProperties"] != false {
		t.Errorf("widget_index filters schema = %v, want object with additionalProperties false", props["filters"])
	}

	filterProps, _ := filters["properties"].(map[string]any)
	for _, name := range []string{"name", "price_cents", "state"} {
		if _, ok := filterProps[name]; !ok {
			t.Errorf("widget_index filters missing query field %q: %v", name, filterProps)
		}
	}

	for _, name := range []string{"sorts", "include"} {
		prop, ok := props[name].(map[string]any)
		if !ok || prop["type"] != "array" {
			t.Errorf("widget_index property %s = %v, want array", name, props[name])
		}
	}

	if len(tool.InputSchema.Required) != 0 {
		t.Errorf("widget_index required = %v, want none", tool.InputSchema.Required)
	}

	if tool.OutputSchema.Type != "object" {
		t.Errorf("widget_index output schema = %+v, want page object", tool.OutputSchema)
	}
	for _, field := range []string{"items", "total", "limit", "offset"} {
		if _, ok := tool.OutputSchema.Properties[field]; !ok {
			t.Errorf("widget_index output schema missing %q: %v", field, tool.OutputSchema.Properties)
		}
	}
	if !reflect.DeepEqual(tool.OutputSchema.Required, []string{"items", "total", "limit", "offset"}) {
		t.Errorf("widget_index output required = %v", tool.OutputSchema.Required)
	}
	items, _ := tool.OutputSchema.Properties["items"].(map[string]any)
	itemSchema, _ := items["items"].(map[string]any)
	itemProps, _ := itemSchema["properties"].(map[string]any)
	for _, hidden := range []string{"secret", "leak"} {
		if _, ok := itemProps[hidden]; ok {
			t.Errorf("widget_index output schema leaked hidden %q: %v", hidden, itemProps)
		}
	}
}

func assertShowSchema(t *testing.T, tool mcplib.Tool) {
	t.Helper()

	assertPrimarySchema(t, tool, "widget_id")
	if _, ok := tool.InputSchema.Properties["include"]; !ok {
		t.Errorf("widget_show schema missing include: %v", tool.InputSchema.Properties)
	}
}

func assertPrimarySchema(t *testing.T, tool mcplib.Tool, primary string) {
	t.Helper()

	if tool.InputSchema.Type != "object" {
		t.Errorf("%s schema type = %q, want object", tool.Name, tool.InputSchema.Type)
	}

	prop, ok := tool.InputSchema.Properties[primary].(map[string]any)
	if !ok || prop["type"] != "string" {
		t.Errorf("%s property %s = %v, want string", tool.Name, primary, tool.InputSchema.Properties[primary])
	}

	if !reflect.DeepEqual(tool.InputSchema.Required, []string{primary}) {
		t.Errorf("%s required = %v, want [%s]", tool.Name, tool.InputSchema.Required, primary)
	}
}

func assertStoreSchema(t *testing.T, tool mcplib.Tool) {
	t.Helper()

	props := tool.InputSchema.Properties
	for _, hidden := range []string{"secret", "leak", "computed", "created_at", "customer", "items", "display_name_json"} {
		if _, ok := props[hidden]; ok {
			t.Errorf("widget_store schema leaked non-writable/hidden field %q", hidden)
		}
	}

	for _, visible := range []string{"widget_id", "name", "price_cents", "status", "customer_id", "display_name"} {
		if _, ok := props[visible]; !ok {
			t.Errorf("widget_store schema missing %q", visible)
		}
	}

	name, _ := props["name"].(map[string]any)
	if name["type"] != "string" || name["minLength"] != float64(2) {
		t.Errorf("widget_store name schema = %v, want string minLength 2", name)
	}

	price, _ := props["price_cents"].(map[string]any)
	if price["type"] != "integer" || price["minimum"] != float64(0) {
		t.Errorf("widget_store price_cents schema = %v, want integer minimum 0", price)
	}

	status, _ := props["status"].(map[string]any)
	if status["type"] != "string" || !reflect.DeepEqual(status["enum"], []any{"draft", "published"}) {
		t.Errorf("widget_store status schema = %v, want enum [draft published]", status)
	}

	if !reflect.DeepEqual(tool.InputSchema.Required, []string{"name"}) {
		t.Errorf("widget_store required = %v, want [name]", tool.InputSchema.Required)
	}
}

func assertUpdateSchema(t *testing.T, tool mcplib.Tool) {
	t.Helper()

	props := tool.InputSchema.Properties
	for _, hidden := range []string{"secret", "leak", "computed", "created_at", "customer", "items"} {
		if _, ok := props[hidden]; ok {
			t.Errorf("widget_update schema leaked non-writable/hidden field %q", hidden)
		}
	}

	if _, ok := props["widget_id"]; !ok {
		t.Error("widget_update schema missing primary widget_id")
	}

	if _, ok := props["name"]; !ok {
		t.Error("widget_update schema missing writable name")
	}

	if !contains(tool.InputSchema.Required, "widget_id") {
		t.Errorf("widget_update required = %v, want widget_id", tool.InputSchema.Required)
	}
}

func assertCustomSchema(t *testing.T, tool mcplib.Tool) {
	t.Helper()

	props := tool.InputSchema.Properties
	for _, hidden := range []string{"secret", "leak"} {
		if _, ok := props[hidden]; ok {
			t.Errorf("widget_publish schema leaked hidden field %q", hidden)
		}
	}

	for _, visible := range []string{"id", "channel", "request_id", "dry_run"} {
		if _, ok := props[visible]; !ok {
			t.Errorf("widget_publish schema missing %q", visible)
		}
	}

	channel, _ := props["channel"].(map[string]any)
	if !reflect.DeepEqual(channel["enum"], []any{"email", "sms"}) {
		t.Errorf("widget_publish channel schema = %v, want enum [email sms]", channel)
	}

	dryRun, _ := props["dry_run"].(map[string]any)
	if dryRun["type"] != "boolean" {
		t.Errorf("widget_publish dry_run schema = %v, want boolean", dryRun)
	}

	if !reflect.DeepEqual(tool.InputSchema.Required, []string{"id", "channel"}) {
		t.Errorf("widget_publish required = %v, want [id channel]", tool.InputSchema.Required)
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}

	return false
}

func TestAdapter_filtersDisabledUnselectedAndOverriddenTools(t *testing.T) {
	t.Run("disabled model action is absent", testDisabledToolAction)
	t.Run("action whitelist filters tools", testToolActionWhitelist)
	t.Run("custom action with no defaults", testCustomActionWithNoDefaults)
	t.Run("model whitelist filters models", testModelWhitelist)
	t.Run("tool names can be overridden", testToolNameOverride)
}

func testDisabledToolAction(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.DisableActions(model.ActionDestroy))
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)
	tools := listTools(t, client)

	if _, ok := tools["widget_destroy"]; ok {
		t.Error("disabled destroy action registered")
	}

	if _, ok := tools["widget_show"]; !ok {
		t.Error("enabled show action missing")
	}
}

func testToolActionWhitelist(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{
		Actions: map[string][]string{"Widget": {"index", "publish"}},
	})
	client := connect(t, srv)
	tools := listTools(t, client)

	if len(tools) != 2 {
		t.Fatalf("tools = %v, want widget_index + widget_publish", tools)
	}

	for _, name := range []string{"widget_index", "widget_publish"} {
		if _, ok := tools[name]; !ok {
			t.Errorf("selected tool %s missing", name)
		}
	}
}

func testCustomActionWithNoDefaults(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), model.WithoutCRUD(), publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)
	tools := listTools(t, client)

	if len(tools) != 1 || tools["widget_publish"].Name != "widget_publish" {
		t.Errorf("tools = %v, want only widget_publish", tools)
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

	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{Models: []string{"Widget"}})
	client := connect(t, srv)
	tools := listTools(t, client)

	if _, ok := tools["customer_ping"]; ok {
		t.Error("unselected model tool present")
	}

	if _, ok := tools["widget_publish"]; !ok {
		t.Error("selected model tool missing")
	}
}

func testToolNameOverride(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{
		ToolNames: map[string]map[string]string{
			"Widget": {"publish": "widgets_send"},
		},
	})
	client := connect(t, srv)
	tools := listTools(t, client)

	if _, ok := tools["widgets_send"]; !ok {
		t.Error("overridden tool name widgets_send missing")
	}

	if _, ok := tools["widget_publish"]; ok {
		t.Error("default tool name still present after override")
	}
}

func TestNew_rejectsInvalidSelectionsAndOverrides(t *testing.T) {
	t.Run("disabled action selection", func(t *testing.T) {
		catalog := newWidgetCatalog(t, newWidgetRepo(), model.DisableActions(model.ActionDestroy))

		_, err := modelmcp.New(catalog, modelmcp.Options{
			Actions: map[string][]string{"Widget": {"destroy"}},
		})
		if err == nil || !strings.Contains(err.Error(), "not enabled") {
			t.Errorf("New error = %v, want not enabled", err)
		}
	})

	t.Run("unknown model selection", func(t *testing.T) {
		catalog := newWidgetCatalog(t, newWidgetRepo())

		if _, err := modelmcp.New(catalog, modelmcp.Options{Models: []string{"Missing"}}); err == nil {
			t.Error("unknown model selection did not fail")
		}
	})

	t.Run("unselected tool name override", func(t *testing.T) {
		catalog := newWidgetCatalog(t, newWidgetRepo())
		_, err := modelmcp.New(catalog, modelmcp.Options{
			Actions:   map[string][]string{"Widget": {"index"}},
			ToolNames: map[string]map[string]string{"Widget": {"show": "widgets_get"}},
		})
		if err == nil || !strings.Contains(err.Error(), "unselected") {
			t.Errorf("New error = %v, want unselected", err)
		}
	})

	t.Run("duplicate tool names", func(t *testing.T) {
		catalog := newWidgetCatalog(t, newWidgetRepo())
		_, err := modelmcp.New(catalog, modelmcp.Options{
			ToolNames: map[string]map[string]string{"Widget": {"show": "widget_store"}},
		})
		if err == nil || !strings.Contains(err.Error(), "used by both") {
			t.Errorf("New error = %v, want duplicate tool name", err)
		}
	})

	t.Run("invalid tool name characters", func(t *testing.T) {
		catalog := newWidgetCatalog(t, newWidgetRepo())
		_, err := modelmcp.New(catalog, modelmcp.Options{
			ToolNames: map[string]map[string]string{"Widget": {"show": "bad tool"}},
		})
		if err == nil || !strings.Contains(err.Error(), "unsupported character") {
			t.Errorf("New error = %v, want unsupported character", err)
		}
	})
}
