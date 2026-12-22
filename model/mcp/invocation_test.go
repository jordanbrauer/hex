package modelmcp_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	modelmcp "github.com/jordanbrauer/hex/model/mcp"
)

func TestAdapter_dispatchesModelActionsThroughMCP(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = Widget{
		ID:          "w1",
		Name:        "Sprocket",
		PriceCents:  1200,
		Status:      "draft",
		Secret:      "top-secret",
		Computed:    "server-computed",
		CreatedAt:   time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		CustomerID:  "c1",
		Customer:    &Customer{ID: "c1", Name: "Customer"},
		Items:       []Item{{ID: "i1", WidgetID: "w1"}},
		DisplayName: "Sprocket Display",
	}

	catalog := newWidgetCatalog(t, repo, publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	assertIndexCall(t, client, repo)
	assertShowProjection(t, client, repo)
	assertStoreCall(t, client, repo)
	assertUpdateCall(t, client, repo)
	assertDestroyCall(t, client, repo)
	assertPublishCall(t, client)
}

func assertIndexCall(t *testing.T, client *mcpClient, repo *widgetRepo) {
	t.Helper()

	res := callTool(t, client, "widget_index", fixtureArgs(t, "index_arguments.json"))
	if res.IsError {
		t.Fatalf("widget_index error: %s", resultText(t, res))
	}

	want := fixtureListQuery{
		Limit:  2,
		Offset: 1,
		Filters: map[string]any{
			"name":        "Sprocket",
			"price_cents": 1200,
			"status":      WidgetStatus("draft"),
		},
		Sorts:   []string{"-name", "price_cents"},
		Include: []string{"customer", "items"},
	}
	if !reflect.DeepEqual(repo.listQuery, want) {
		t.Errorf("list query = %+v, want %+v", repo.listQuery, want)
	}

	page, ok := decodeResult(t, res).(map[string]any)
	if !ok {
		t.Fatalf("index result = %v, want page object", decodeResult(t, res))
	}

	items, ok := page["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("index result = %v, want one widget", decodeResult(t, res))
	}

	first := items[0].(map[string]any)
	if first["widget_id"] != "w1" || first["name"] != "Sprocket" {
		t.Errorf("index item = %v", first)
	}
}

func assertShowProjection(t *testing.T, client *mcpClient, repo *widgetRepo) {
	t.Helper()

	res := callTool(t, client, "widget_show", map[string]any{
		"widget_id": "w1",
		"include":   []any{"customer", "items"},
	})
	if res.IsError {
		t.Fatalf("widget_show error: %s", resultText(t, res))
	}

	show, ok := decodeResult(t, res).(map[string]any)
	if !ok {
		t.Fatalf("show result = %v, want object", decodeResult(t, res))
	}

	if show["widget_id"] != "w1" || show["name"] != "Sprocket" || show["computed"] != "server-computed" {
		t.Errorf("show result = %v", show)
	}

	for _, hidden := range []string{"secret", "leak", "display_name_json"} {
		if _, ok := show[hidden]; ok {
			t.Errorf("show result leaked %q: %v", hidden, show)
		}
	}

	if show["display_name"] != "Sprocket Display" {
		t.Errorf("show display_name = %v, want Sprocket Display", show["display_name"])
	}

	if show["created_at"] != "2026-01-02T03:04:05Z" {
		t.Errorf("show created_at = %v, want RFC3339", show["created_at"])
	}

	if customer, _ := show["customer"].(map[string]any); customer["id"] != "c1" || customer["name"] != "Customer" {
		t.Errorf("show customer = %v", show["customer"])
	}

	items, _ := show["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("show items = %v, want one", show["items"])
	}

	if item, _ := items[0].(map[string]any); item["id"] != "i1" || item["widget_id"] != "w1" {
		t.Errorf("show items[0] = %v", items[0])
	}

	showQuery := repo.showQuerySnapshot()
	if !reflect.DeepEqual(showQuery.Include, []string{"customer", "items"}) {
		t.Errorf("show include = %v, want [customer items]", showQuery.Include)
	}
}

func assertStoreCall(t *testing.T, client *mcpClient, repo *widgetRepo) {
	t.Helper()

	res := callTool(t, client, "widget_store", fixtureArgs(t, "store_arguments.json"))
	if res.IsError {
		t.Fatalf("widget_store error: %s", resultText(t, res))
	}

	stored, ok := repo.records["w1"]
	if !ok {
		t.Fatalf("repo records = %v, want w1", repo.records)
	}

	if stored.ID != "w1" || stored.Name != "Sprocket" || stored.PriceCents != 1200 || stored.Status != "draft" {
		t.Errorf("stored widget = %+v", stored)
	}

	if stored.CustomerID != "c1" || stored.DisplayName != "Sprocket Display" {
		t.Errorf("stored fields = %+v", stored)
	}

	if stored.Secret != "" || stored.Computed != "" || !stored.CreatedAt.IsZero() {
		t.Errorf("readonly/hidden/transient fields were bound: %+v", stored)
	}

	out, _ := decodeResult(t, res).(map[string]any)
	if out["widget_id"] != "w1" || out["display_name"] != "Sprocket Display" {
		t.Errorf("store result = %v", out)
	}
}

func assertUpdateCall(t *testing.T, client *mcpClient, repo *widgetRepo) {
	t.Helper()

	res := callTool(t, client, "widget_update", fixtureArgs(t, "update_arguments.json"))
	if res.IsError {
		t.Fatalf("widget_update error: %s", resultText(t, res))
	}

	if repo.lastUpdateID != "w1" {
		t.Errorf("update id = %q, want w1", repo.lastUpdateID)
	}

	out, _ := decodeResult(t, res).(map[string]any)
	if out["widget_id"] != "w1" || out["name"] != "Updated" || out["status"] != "published" {
		t.Errorf("update result = %v", out)
	}
}

func assertDestroyCall(t *testing.T, client *mcpClient, repo *widgetRepo) {
	t.Helper()

	res := callTool(t, client, "widget_destroy", map[string]any{"widget_id": "w1"})
	if res.IsError {
		t.Fatalf("widget_destroy error: %s", resultText(t, res))
	}

	if repo.count("Delete") != 1 {
		t.Errorf("Delete calls = %d, want 1", repo.count("Delete"))
	}

	if got, _ := decodeResult(t, res).(map[string]any); len(got) != 0 {
		t.Errorf("destroy result = %v, want empty object", got)
	}
}

func assertPublishCall(t *testing.T, client *mcpClient) {
	t.Helper()

	res := callTool(t, client, "widget_publish", fixtureArgs(t, "publish_arguments.json"))
	if res.IsError {
		t.Fatalf("widget_publish error: %s", resultText(t, res))
	}

	out, _ := decodeResult(t, res).(map[string]any)
	if out["id"] != "w1" || out["channel"] != "email" || out["published"] != true {
		t.Errorf("publish result = %v", out)
	}

	if out["request_id"] != "req-1" || out["dry_run"] != true {
		t.Errorf("publish input fields = %v", out)
	}

	for _, hidden := range []string{"hidden", "hidden_leak", "secret"} {
		if _, ok := out[hidden]; ok {
			t.Errorf("publish result leaked %q: %v", hidden, out)
		}
	}
}

func TestAdapter_mapsBindValidationAndTypedErrorsToToolErrors(t *testing.T) {
	t.Run("validation failure is a tool error with model context", testValidationToolErrors)
	t.Run("typed model and repository errors propagate", testTypedToolErrors)
	t.Run("missing and mistyped arguments are bind errors", testBindToolErrors)
}

func testValidationToolErrors(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	res := callTool(t, client, "widget_store", fixtureArgs(t, "invalid_store_arguments.json"))
	if !res.IsError {
		t.Fatal("invalid store was not a tool error")
	}

	text := resultText(t, res)
	for _, want := range []string{"model Widget action store", "validation failed", "name", "price_cents", "status"} {
		if !strings.Contains(text, want) {
			t.Errorf("error text = %q, want %q", text, want)
		}
	}

	if repo.count("Create") != 0 {
		t.Errorf("Create calls = %d for invalid input, want 0", repo.count("Create"))
	}

	publish := callTool(t, client, "widget_publish", fixtureArgs(t, "invalid_publish_arguments.json"))
	if !publish.IsError {
		t.Fatal("invalid publish was not a tool error")
	}

	publishText := resultText(t, publish)
	if !strings.Contains(publishText, "model Widget action publish") || !strings.Contains(publishText, "channel") {
		t.Errorf("publish validation error = %q", publishText)
	}
}

func testTypedToolErrors(t *testing.T) {
	repo := newWidgetRepo()
	repo.setError("Get", errors.New(errors.CodeNotFound, "widget missing"))
	repo.setError("Create", errors.New(errors.CodeConflict, "duplicate widget"))

	catalog := newWidgetCatalog(t, repo, publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	show := callTool(t, client, "widget_show", map[string]any{"widget_id": "missing"})
	if !show.IsError {
		t.Fatal("show not-found was not a tool error")
	}

	showText := resultText(t, show)
	if !strings.Contains(showText, "model Widget action show") || !strings.Contains(showText, "widget missing") {
		t.Errorf("show error = %q", showText)
	}

	store := callTool(t, client, "widget_store", fixtureArgs(t, "store_arguments.json"))
	if !store.IsError {
		t.Fatal("store conflict was not a tool error")
	}

	storeText := resultText(t, store)
	if !strings.Contains(storeText, "model Widget action store") || !strings.Contains(storeText, "duplicate widget") {
		t.Errorf("store error = %q", storeText)
	}

	conflict := callTool(t, client, "widget_publish", fixtureArgs(t, "conflict_publish_arguments.json"))
	if !conflict.IsError {
		t.Fatal("publish conflict was not a tool error")
	}

	conflictText := resultText(t, conflict)
	if !strings.Contains(conflictText, "model Widget action publish") || !strings.Contains(conflictText, "already published") {
		t.Errorf("publish error = %q", conflictText)
	}
}

func testBindToolErrors(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo)
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	missing := callTool(t, client, "widget_show", map[string]any{})
	if !missing.IsError {
		t.Fatal("missing primary argument was not a tool error")
	}

	missingText := resultText(t, missing)
	if !strings.Contains(missingText, "invalid arguments") || !strings.Contains(missingText, "widget_id") {
		t.Errorf("missing argument error = %q", missingText)
	}

	wrongPrimary := callTool(t, client, "widget_show", map[string]any{"widget_id": 42})
	if !wrongPrimary.IsError {
		t.Fatal("mistyped primary argument was not a tool error")
	}

	wrongPrimaryText := resultText(t, wrongPrimary)
	if !strings.Contains(wrongPrimaryText, "invalid arguments") || !strings.Contains(wrongPrimaryText, "want string") {
		t.Errorf("wrong primary error = %q", wrongPrimaryText)
	}

	wrongField := callTool(t, client, "widget_store", map[string]any{
		"widget_id":   "w1",
		"name":        "Sprocket",
		"price_cents": "many",
	})
	if !wrongField.IsError {
		t.Fatal("mistyped field argument was not a tool error")
	}

	wrongFieldText := resultText(t, wrongField)
	if !strings.Contains(wrongFieldText, "invalid arguments") || !strings.Contains(wrongFieldText, "price_cents") {
		t.Errorf("wrong field error = %q", wrongFieldText)
	}

	if repo.count("Create") != 0 {
		t.Errorf("Create calls = %d for bad arguments, want 0", repo.count("Create"))
	}
}

func TestAdapter_coexistsWithExistingMCPToolsAndResources(t *testing.T) {
	srv := newMCP()
	srv.Tool("search_wiki", "Search the docs", func(context.Context, map[string]any) (string, error) {
		return "custom pong", nil
	}, mcplib.WithReadOnlyHintAnnotation(true))
	srv.Tool("ping", "Replies with pong", func(context.Context, map[string]any) (string, error) {
		return "pong", nil
	})
	srv.Resource("hex://about", "about", "text/plain", func(context.Context) (string, error) {
		return "hex framework", nil
	})

	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption())
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	tools := listTools(t, client)
	for _, name := range []string{"search_wiki", "ping", "widget_index", "widget_publish"} {
		if _, ok := tools[name]; !ok {
			t.Errorf("tool %s missing from coexisting server: %v", name, tools)
		}
	}

	custom := callTool(t, client, "search_wiki", nil)
	if custom.IsError || resultText(t, custom) != "custom pong" {
		t.Errorf("custom tool result = %q error=%v", resultText(t, custom), custom.IsError)
	}

	modelRes := callTool(t, client, "widget_index", nil)
	if modelRes.IsError {
		t.Errorf("model tool on coexisting server failed: %s", resultText(t, modelRes))
	}

	resource, err := client.ReadResource(context.Background(), mcplib.ReadResourceRequest{
		Params: mcplib.ReadResourceParams{URI: "hex://about"},
	})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}

	contents, ok := resource.Contents[0].(mcplib.TextResourceContents)
	if !ok || contents.Text != "hex framework" || contents.MIMEType != "text/plain" {
		t.Errorf("resource contents = %+v", resource.Contents)
	}
}

func TestAdapter_mountRefusesToReplaceExistingTool(t *testing.T) {
	srv := newMCP()
	srv.Tool("widget_index", "Custom tool with the same name", func(context.Context, map[string]any) (string, error) {
		return "custom", nil
	})

	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo)
	adapter, err := modelmcp.New(catalog, modelmcp.Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := adapter.Mount(srv); err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("Mount error = %v, want already registered", err)
	}

	client := connect(t, srv)
	tools := listTools(t, client)
	if len(tools) != 1 || tools["widget_index"].Name != "widget_index" {
		t.Errorf("tools after failed mount = %v, want only existing widget_index", tools)
	}

	res := callTool(t, client, "widget_index", nil)
	if res.IsError || resultText(t, res) != "custom" {
		t.Errorf("existing tool result = %q error=%v, want custom", resultText(t, res), res.IsError)
	}
}

func TestAdapter_preservesActionContextAndHooksThroughDispatcher(t *testing.T) {
	repo := newWidgetRepo()
	log := &hookLog{}
	catalog := newWidgetCatalog(t, repo, hooksOption(log))
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	res := callTool(t, client, "widget_store", fixtureArgs(t, "store_arguments.json"))
	if res.IsError {
		t.Fatalf("store error: %s", resultText(t, res))
	}

	events := log.snapshot()
	if len(events) != 3 {
		t.Fatalf("hook events = %v, want before/after/after_commit", events)
	}

	wantPhases := []model.HookPhase{model.HookPhaseBefore, model.HookPhaseAfter, model.HookPhaseAfterCommit}
	for i, event := range events {
		if event.phase != wantPhases[i] {
			t.Errorf("event %d phase = %q, want %q", i, event.phase, wantPhases[i])
		}
	}
}

func TestAdapter_usesProvidedSharedDispatcher(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = Widget{ID: "w1", Name: "Sprocket", Status: "draft"}
	catalog := newWidgetCatalog(t, repo, publishOption())

	seen := make(chan string, 4)
	dispatcher, err := model.NewDispatcher(catalog, model.WithInterceptor(
		model.InterceptorFunc(func(ctx context.Context, call model.ActionCall, next model.ExecuteFunc) (any, error) {
			seen <- call.Model.Name() + "." + call.Action.Name

			return next(ctx, call)
		}),
	))
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{Dispatcher: dispatcher})
	client := connect(t, srv)

	res := callTool(t, client, "widget_show", map[string]any{"widget_id": "w1"})
	if res.IsError {
		t.Fatalf("show error: %s", resultText(t, res))
	}

	if got := <-seen; got != "Widget.show" {
		t.Errorf("intercepted call = %q, want Widget.show", got)
	}

	publish := callTool(t, client, "widget_publish", fixtureArgs(t, "publish_arguments.json"))
	if publish.IsError {
		t.Fatalf("publish error: %s", resultText(t, publish))
	}

	if got := <-seen; got != "Widget.publish" {
		t.Errorf("intercepted call = %q, want Widget.publish", got)
	}
}
