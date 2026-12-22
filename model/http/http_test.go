package modelhttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/model/http"
	"github.com/jordanbrauer/hex/model/openapi"
	"github.com/jordanbrauer/hex/web"
)

func newWidgetCatalog(t *testing.T, repo *widgetRepo, opts ...model.Option) *model.Catalog {
	t.Helper()

	options := append([]model.Option{model.WithRepository(repo)}, opts...)

	catalog, err := model.NewCatalog(model.Define[Widget](options...))
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	return catalog
}

func newAdapter(t *testing.T, catalog *model.Catalog, opts modelhttp.Options) *modelhttp.Adapter {
	t.Helper()

	adapter, err := modelhttp.New(catalog, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return adapter
}

func newServer(t *testing.T, adapter *modelhttp.Adapter, middleware ...echo.MiddlewareFunc) *web.Server {
	t.Helper()

	srv := web.New(web.Options{DisableLogger: true})
	if err := adapter.Mount(srv, middleware...); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	return srv
}

func doRequest(
	srv *web.Server,
	method, target string,
	body []byte,
	headers map[string]string,
) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	srv.Echo().ServeHTTP(rec, req)

	return rec
}

func decodeMap(t *testing.T, data []byte) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode JSON object: %v\n%s", err, data)
	}

	return out
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) modelhttp.Problem {
	t.Helper()

	var out modelhttp.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode problem+json: %v\n%s", err, rec.Body.String())
	}

	return out
}

func getPath(t *testing.T, value any, keys ...any) any {
	t.Helper()

	current := value
	for _, key := range keys {
		switch typed := key.(type) {
		case string:
			object, ok := current.(map[string]any)
			if !ok {
				t.Fatalf("path %v: got %T, want object", keys, current)
			}

			current, ok = object[typed]
			if !ok {
				t.Fatalf("path %v: missing key %q in %v", keys, typed, object)
			}
		case int:
			list, ok := current.([]any)
			if !ok || typed >= len(list) {
				t.Fatalf("path %v: got %T, want array with index %d", keys, current, typed)
			}

			current = list[typed]
		default:
			t.Fatalf("unsupported path key %T", key)
		}
	}

	return current
}

func fetchSpec(t *testing.T, srv *web.Server, path string) map[string]any {
	t.Helper()

	rec := doRequest(srv, http.MethodGet, path, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200: %s", path, rec.Code, rec.Body.String())
	}

	return decodeMap(t, rec.Body.Bytes())
}

func TestAdapter_servesOpenAPI31AtDefaultAndConfiguredPath(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	rec := doRequest(srv, http.MethodGet, "/openapi.json", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json = %d, want 200", rec.Code)
	}

	if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationJSON) {
		t.Errorf("spec content type = %q, want application/json", ct)
	}

	doc := decodeMap(t, rec.Body.Bytes())
	if doc["openapi"] != "3.1.0" {
		t.Errorf("openapi = %v, want 3.1.0", doc["openapi"])
	}

	if got := getPath(t, doc, "info", "title"); got != openapi.DefaultTitle {
		t.Errorf("info.title = %v, want %s", got, openapi.DefaultTitle)
	}

	if string(adapter.Spec()) != rec.Body.String() {
		t.Error("Adapter.Spec does not match the served document")
	}

	configured := newAdapter(t, catalog, modelhttp.Options{
		Prefix:      "/api",
		SpecPath:    "/api/openapi.json",
		Title:       "Widget API",
		Version:     "2.1.0",
		Description: "Widgets over HTTP",
		Servers:     []openapi.Server{{URL: "https://api.example.com", Description: "prod"}},
	})
	configuredSrv := newServer(t, configured)

	if rec := doRequest(configuredSrv, http.MethodGet, "/openapi.json", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("default spec path when configured elsewhere = %d, want 404", rec.Code)
	}

	configuredDoc := fetchSpec(t, configuredSrv, "/api/openapi.json")
	if got := getPath(t, configuredDoc, "info", "title"); got != "Widget API" {
		t.Errorf("info.title = %v, want Widget API", got)
	}

	if got := getPath(t, configuredDoc, "info", "version"); got != "2.1.0" {
		t.Errorf("info.version = %v, want 2.1.0", got)
	}

	if got := getPath(t, configuredDoc, "servers", 0, "url"); got != "https://api.example.com" {
		t.Errorf("servers[0].url = %v", got)
	}

	paths := getPath(t, configuredDoc, "paths").(map[string]any)
	for _, want := range []string{"/api/widgets", "/api/widgets/{widget_id}", "/api/widgets/publish"} {
		if _, ok := paths[want]; !ok {
			t.Errorf("configured paths missing %q: %v", want, keysOf(paths))
		}
	}

	disabled := newAdapter(t, catalog, modelhttp.Options{SpecPath: "-"})
	disabledSrv := newServer(t, disabled)
	if rec := doRequest(disabledSrv, http.MethodGet, "/openapi.json", nil, nil); rec.Code != http.StatusNotFound {
		t.Errorf("disabled spec route = %d, want 404", rec.Code)
	}
}

func containsString(values []any, want string) bool {
	for _, value := range values {
		if text, ok := value.(string); ok && text == want {
			return true
		}
	}

	return false
}

func keysOf(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}

	return keys
}

func TestAdapter_specDescribesPathsParametersSchemasAndErrors(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	doc := fetchSpec(t, srv, "/openapi.json")

	assertSpecPaths(t, doc)
	assertModelSchemas(t, doc)
	assertCustomActionSchema(t, doc)
	assertErrorResponses(t, doc)
	assertRefsResolve(t, doc)
	assertUniqueOperationIDs(t, doc)
}

func assertSpecPaths(t *testing.T, doc map[string]any) {
	t.Helper()

	assertMethod(t, doc, "/widgets", "get", "Widget_index")
	assertMethod(t, doc, "/widgets", "post", "Widget_store")
	assertMethod(t, doc, "/widgets/{widget_id}", "get", "Widget_show")
	assertMethod(t, doc, "/widgets/{widget_id}", "patch", "Widget_update")
	assertMethod(t, doc, "/widgets/{widget_id}", "delete", "Widget_destroy")
	assertMethod(t, doc, "/widgets/publish", "post", "Widget_publish")

	pathParams := getPath(t, doc, "paths", "/widgets/{widget_id}", "get", "parameters").([]any)
	var showParams = map[string]string{}
	for _, item := range pathParams {
		param := item.(map[string]any)
		showParams[param["name"].(string)] = param["in"].(string)
	}
	if showParams["widget_id"] != "path" || showParams["include"] != "query" {
		t.Errorf("show params = %v, want path widget_id and query include", showParams)
	}

	indexParams := getPath(t, doc, "paths", "/widgets", "get", "parameters").([]any)
	seen := map[string]string{}
	for _, item := range indexParams {
		param := item.(map[string]any)
		seen[param["name"].(string)] = param["in"].(string)
	}

	for _, name := range []string{"limit", "offset", "filter.name", "filter.price_cents", "filter.state", "sort", "include"} {
		if seen[name] != "query" {
			t.Errorf("index param %q = %q, want query; all=%v", name, seen[name], seen)
		}
	}

	indexResponse := getPath(t, doc, "paths", "/widgets", "get", "responses", "200", "content", "application/json", "schema")
	if indexResponse.(map[string]any)["type"] != "object" {
		t.Errorf("index 200 schema = %v, want Page object", indexResponse)
	}

	if ref := getPath(t, indexResponse, "properties", "items", "items", "$ref"); ref != "#/components/schemas/Widget" {
		t.Errorf("index items ref = %v", ref)
	}

	for _, field := range []string{"total", "limit", "offset"} {
		if got := getPath(t, indexResponse, "properties", field, "type"); got != "integer" {
			t.Errorf("index %s schema type = %v, want integer", field, got)
		}
	}

	for _, field := range []string{"items", "total", "limit", "offset"} {
		if !containsString(getPath(t, indexResponse, "required").([]any), field) {
			t.Errorf("index Page schema required missing %q: %v", field, indexResponse)
		}
	}

	if ref := getPath(t, doc, "paths", "/widgets", "post", "requestBody", "content", "application/json", "schema", "$ref"); ref != "#/components/schemas/WidgetInput" {
		t.Errorf("store request schema = %v, want WidgetInput", ref)
	}

	if ref := getPath(t, doc, "paths", "/widgets", "post", "responses", "201", "content", "application/json", "schema", "$ref"); ref != "#/components/schemas/Widget" {
		t.Errorf("store response schema = %v, want Widget", ref)
	}

	assertMethod(t, doc, "/widgets/{widget_id}", "delete", "Widget_destroy")
	destroyResponses := getPath(t, doc, "paths", "/widgets/{widget_id}", "delete", "responses").(map[string]any)
	if _, hasContent := destroyResponses["204"].(map[string]any)["content"]; hasContent {
		t.Errorf("destroy 204 response = %v, want no content", destroyResponses["204"])
	}
}

func assertMethod(t *testing.T, doc map[string]any, path, method, operationID string) {
	t.Helper()

	operation := getPath(t, doc, "paths", path, method)
	if got := getPath(t, operation, "operationId"); got != operationID {
		t.Errorf("%s %s operationId = %v, want %s", method, path, got, operationID)
	}
}

func assertModelSchemas(t *testing.T, doc map[string]any) {
	t.Helper()

	schemas := getPath(t, doc, "components", "schemas").(map[string]any)
	for _, name := range []string{"Widget", "WidgetInput", "Customer", "Item", "Problem", "FieldError", "PublishInput", "PublishOutput"} {
		if _, ok := schemas[name]; !ok {
			t.Errorf("components.schemas missing %q: %v", name, keysOf(schemas))
		}
	}

	widget := getPath(t, schemas, "Widget", "properties").(map[string]any)
	if _, ok := widget["secret"]; ok {
		t.Error("Widget schema leaked httpx-hidden secret field")
	}

	if _, ok := widget["leak"]; ok {
		t.Error("Widget schema consulted json tag instead of httpx")
	}

	if _, ok := widget["display_name"]; !ok {
		t.Error("Widget schema missing httpx display_name field")
	}

	if _, ok := widget["display_name_json"]; ok {
		t.Error("Widget schema used json tag name")
	}

	status := getPath(t, widget, "status").(map[string]any)
	if status["type"] != "string" || !reflect.DeepEqual(status["enum"], []any{"draft", "published"}) {
		t.Errorf("Widget status schema = %v", status)
	}

	created := getPath(t, widget, "created_at").(map[string]any)
	if created["format"] != "date-time" || created["readOnly"] != true {
		t.Errorf("Widget created_at schema = %v, want date-time readOnly", created)
	}

	computed := getPath(t, widget, "computed").(map[string]any)
	if computed["readOnly"] != true {
		t.Errorf("Widget computed schema = %v, want readOnly", computed)
	}

	items := getPath(t, widget, "items").(map[string]any)
	if items["type"] != "array" || getPath(t, items, "items", "$ref") != "#/components/schemas/Item" {
		t.Errorf("Widget items relation schema = %v", items)
	}

	customer := getPath(t, widget, "customer").(map[string]any)
	if getPath(t, customer, "anyOf", 0, "$ref") != "#/components/schemas/Customer" {
		t.Errorf("Widget customer relation schema = %v", customer)
	}

	inputProps := getPath(t, schemas, "WidgetInput", "properties").(map[string]any)
	for _, hidden := range []string{"secret", "computed", "created_at", "customer", "items"} {
		if _, ok := inputProps[hidden]; ok {
			t.Errorf("WidgetInput included non-writable field %q", hidden)
		}
	}

	if _, ok := inputProps["name"]; !ok {
		t.Error("WidgetInput missing name")
	}

	required := getPath(t, schemas, "WidgetInput", "required")
	if !reflect.DeepEqual(required, []any{"name"}) {
		t.Errorf("WidgetInput required = %v, want [name]", required)
	}

	if got := getPath(t, inputProps, "name", "minLength"); got != float64(2) {
		t.Errorf("WidgetInput name minLength = %v, want 2", got)
	}
}

func assertCustomActionSchema(t *testing.T, doc map[string]any) {
	t.Helper()

	publish := getPath(t, doc, "paths", "/widgets/publish", "post")
	params := publish.(map[string]any)["parameters"].([]any)

	byName := map[string]map[string]any{}
	for _, item := range params {
		param := item.(map[string]any)
		byName[param["name"].(string)] = param
	}

	if byName["X-Request-Id"] == nil || byName["X-Request-Id"]["in"] != "header" {
		t.Errorf("publish header parameter missing/wrong: %v", byName)
	}

	if byName["dry_run"] == nil || byName["dry_run"]["in"] != "query" {
		t.Errorf("publish query parameter missing/wrong: %v", byName)
	}

	if byName["dry_run"]["schema"].(map[string]any)["type"] != "boolean" {
		t.Errorf("dry_run schema = %v, want boolean", byName["dry_run"]["schema"])
	}

	if got := getPath(t, publish, "requestBody", "content", "application/json", "schema", "$ref"); got != "#/components/schemas/PublishInput" {
		t.Errorf("publish request ref = %v", got)
	}

	if got := getPath(t, publish, "responses", "200", "content", "application/json", "schema", "$ref"); got != "#/components/schemas/PublishOutput" {
		t.Errorf("publish response ref = %v", got)
	}

	inputProps := getPath(t, doc, "components", "schemas", "PublishInput", "properties").(map[string]any)
	if _, ok := inputProps["id"]; !ok {
		t.Error("PublishInput missing body field id")
	}

	if _, ok := inputProps["channel"]; !ok {
		t.Error("PublishInput missing body field channel")
	}

	if _, ok := inputProps["request_id"]; ok {
		t.Error("PublishInput body schema included header field")
	}

	if _, ok := inputProps["dry_run"]; ok {
		t.Error("PublishInput body schema included query field")
	}
}

func assertErrorResponses(t *testing.T, doc map[string]any) {
	t.Helper()

	for _, path := range []string{"/widgets", "/widgets/{widget_id}", "/widgets/publish"} {
		operations := getPath(t, doc, "paths", path).(map[string]any)
		for method, raw := range operations {
			responses := raw.(map[string]any)["responses"].(map[string]any)
			for _, status := range []string{"400", "401", "403", "404", "409", "422", "429", "500", "503", "504"} {
				if _, ok := responses[status]; !ok {
					t.Errorf("%s %s missing %s problem response", method, path, status)
					continue
				}

				if status == "204" {
					continue
				}

				content := responses[status].(map[string]any)["content"].(map[string]any)
				problem, ok := content["application/problem+json"]
				if !ok {
					t.Errorf("%s %s %s lacks application/problem+json", method, path, status)
					continue
				}

				if ref := getPath(t, problem, "schema", "$ref"); ref != "#/components/schemas/Problem" {
					t.Errorf("%s %s %s problem ref = %v", method, path, status, ref)
				}
			}
		}
	}
}

func assertRefsResolve(t *testing.T, doc map[string]any) {
	t.Helper()

	schemas := getPath(t, doc, "components", "schemas").(map[string]any)
	var walk func(value any)

	walk = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			if ref, ok := typed["$ref"].(string); ok {
				name, isSchemaRef := strings.CutPrefix(ref, "#/components/schemas/")
				if !isSchemaRef {
					t.Errorf("unsupported ref %q", ref)
				} else if _, exists := schemas[name]; !exists {
					t.Errorf("unresolved ref %q", ref)
				}
			}

			for _, child := range typed {
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}

	walk(doc["paths"])
	walk(doc["components"])
}

func assertUniqueOperationIDs(t *testing.T, doc map[string]any) {
	t.Helper()

	seen := map[string]bool{}
	for path, raw := range getPath(t, doc, "paths").(map[string]any) {
		for method, operation := range raw.(map[string]any) {
			id, _ := operation.(map[string]any)["operationId"].(string)
			if id == "" {
				t.Errorf("%s %s has no operationId", method, path)
				continue
			}

			if seen[id] {
				t.Errorf("duplicate operationId %q", id)
			}

			seen[id] = true
		}
	}
}

func TestAdapter_bindsPathQueryBodyAndHttpxProjection(t *testing.T) {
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

	catalog := newWidgetCatalog(t, repo)
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	assertShowBindingsAndProjection(t, srv, repo)
	assertIndexQueryBinding(t, srv, repo)
	assertStoreBodyBinding(t, srv, repo)
	assertUpdatePathOverridesBody(t, srv, repo)
	assertDestroyAndBadQuery(t, srv, repo)
}

func assertShowBindingsAndProjection(t *testing.T, srv *web.Server, repo *widgetRepo) {
	t.Helper()

	rec := doRequest(srv, http.MethodGet, "/widgets/w1?include=customer&include=items", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET show = %d: %s", rec.Code, rec.Body.String())
	}

	show := decodeMap(t, rec.Body.Bytes())
	if show["widget_id"] != "w1" || show["name"] != "Sprocket" || show["computed"] != "server-computed" {
		t.Errorf("show body = %v", show)
	}

	if _, ok := show["secret"]; ok {
		t.Error("show response leaked hidden field")
	}

	if _, ok := show["leak"]; ok {
		t.Error("show response used json tag")
	}

	if _, ok := show["display_name_json"]; ok {
		t.Error("show response used json tag name")
	}

	if show["display_name"] != "Sprocket Display" {
		t.Errorf("show display_name = %v", show["display_name"])
	}

	if got := getPath(t, show, "created_at"); got != "2026-01-02T03:04:05Z" {
		t.Errorf("show created_at = %v", got)
	}

	if got := getPath(t, show, "customer", "id"); got != "c1" {
		t.Errorf("show relation customer.id = %v", got)
	}

	if got := getPath(t, show, "items", 0, "id"); got != "i1" {
		t.Errorf("show relation items[0].id = %v", got)
	}

	showQuery := repo.showQuerySnapshot()
	if !reflect.DeepEqual(showQuery.Include, []string{"customer", "items"}) {
		t.Errorf("show include = %v, want [customer items]", showQuery.Include)
	}
	if !reflect.DeepEqual(showQuery.Filters, map[string]any{"id": "w1"}) {
		t.Errorf("show filters = %v, want id=w1", showQuery.Filters)
	}
}

func assertIndexQueryBinding(t *testing.T, srv *web.Server, repo *widgetRepo) {
	t.Helper()

	rec := doRequest(srv, http.MethodGet,
		"/widgets?limit=2&offset=1&filter.state=draft&filter.price_cents=1200&filter.name=Sprocket&sort=-name&sort=price_cents&include=customer&include=items",
		nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET index = %d: %s", rec.Code, rec.Body.String())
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

	page := decodeMap(t, rec.Body.Bytes())
	for _, key := range []string{"items", "total", "limit", "offset"} {
		if _, ok := page[key]; !ok {
			t.Errorf("index page missing %q: %v", key, page)
		}
	}

	items, ok := page["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("index items = %v, want one widget", page["items"])
	}
	if _, ok := items[0].(map[string]any)["secret"]; ok {
		t.Error("index item leaked hidden field")
	}
}

func assertStoreBodyBinding(t *testing.T, srv *web.Server, repo *widgetRepo) {
	t.Helper()

	rec := doRequest(srv, http.MethodPost, "/widgets", fixture(t, "store_request.json"), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST store = %d: %s", rec.Code, rec.Body.String())
	}

	stored := repo.records["w1"]
	if stored.ID != "w1" || stored.Name != "Sprocket" || stored.PriceCents != 1200 || stored.Status != "draft" {
		t.Errorf("stored widget = %+v", stored)
	}

	if stored.Secret != "" || stored.Computed != "" || !stored.CreatedAt.IsZero() {
		t.Errorf("readonly/hidden/transient fields were bound: %+v", stored)
	}

	if stored.DisplayName != "Sprocket Display" {
		t.Errorf("display_name = %q, want Sprocket Display", stored.DisplayName)
	}

	body := decodeMap(t, rec.Body.Bytes())
	if body["widget_id"] != "w1" || body["display_name"] != "Sprocket Display" {
		t.Errorf("store response = %v", body)
	}
}

func assertUpdatePathOverridesBody(t *testing.T, srv *web.Server, repo *widgetRepo) {
	t.Helper()

	rec := doRequest(srv, http.MethodPatch, "/widgets/w1", fixture(t, "update_request.json"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH update = %d: %s", rec.Code, rec.Body.String())
	}

	if repo.lastUpdateID != "w1" {
		t.Errorf("update id = %q, want path id w1", repo.lastUpdateID)
	}

	updated := decodeMap(t, rec.Body.Bytes())
	if updated["widget_id"] != "w1" || updated["name"] != "Updated" || updated["status"] != "published" {
		t.Errorf("update response = %v", updated)
	}
}

func assertDestroyAndBadQuery(t *testing.T, srv *web.Server, repo *widgetRepo) {
	t.Helper()

	deleteRec := doRequest(srv, http.MethodDelete, "/widgets/w1", nil, nil)
	if deleteRec.Code != http.StatusNoContent || deleteRec.Body.Len() != 0 {
		t.Errorf("DELETE destroy = %d body=%q, want 204 empty", deleteRec.Code, deleteRec.Body.String())
	}

	if repo.count("Delete") != 1 {
		t.Errorf("Delete calls = %d, want 1", repo.count("Delete"))
	}

	for _, path := range []string{
		"/widgets?limit=nope",
		"/widgets?filter.secret=x",
		"/widgets?filter.price_cents=abc",
		"/widgets?sort=secret",
		"/widgets?sort=-",
		"/widgets?include=missing",
		"/widgets/w1?include=missing",
	} {
		badRec := doRequest(srv, http.MethodGet, path, nil, nil)
		if badRec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400: %s", path, badRec.Code, badRec.Body.String())
			continue
		}

		if ct := badRec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
			t.Errorf("%s content type = %q, want problem+json", path, ct)
		}

		problem := decodeProblem(t, badRec)
		if problem.Status != http.StatusBadRequest || problem.Title != "Bad Request" {
			t.Errorf("%s problem = %+v", path, problem)
		}
	}

	malformed := doRequest(srv, http.MethodPost, "/widgets", fixture(t, "malformed_store_request.json"), nil)
	if malformed.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON = %d, want 400: %s", malformed.Code, malformed.Body.String())
	}

	if p := decodeProblem(t, malformed); p.Title != "Bad Request" || !strings.Contains(p.Detail, "invalid JSON") {
		t.Errorf("malformed JSON problem = %+v", p)
	}
}

func TestAdapter_bindsCustomActionHeaderQueryBodyAndContext(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption(), archiveOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	rec := doRequest(srv, http.MethodPost, "/widgets/publish?dry_run=true", fixture(t, "publish_request.json"), map[string]string{
		"X-Request-Id": "req-1",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST publish = %d: %s", rec.Code, rec.Body.String())
	}

	out := decodeMap(t, rec.Body.Bytes())
	if out["id"] != "w1" || out["channel"] != "email" || out["published"] != true {
		t.Errorf("publish body = %v", out)
	}

	if out["request_id"] != "req-1" {
		t.Errorf("publish header binding request_id = %v", out["request_id"])
	}

	archiveRec := doRequest(srv, http.MethodPost, "/widgets/archive/w9", nil, nil)
	if archiveRec.Code != http.StatusOK {
		t.Fatalf("POST archive = %d: %s", archiveRec.Code, archiveRec.Body.String())
	}

	archived := decodeMap(t, archiveRec.Body.Bytes())
	if archived["widget_id"] != "w9" || archived["archived"] != true {
		t.Errorf("archive body = %v", archived)
	}
}

func TestAdapter_returns422ProblemJSONForValidationFailures(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	rec := doRequest(srv, http.MethodPost, "/widgets", fixture(t, "invalid_store_request.json"), nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid = %d, want 422: %s", rec.Code, rec.Body.String())
	}

	if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("validation content type = %q, want application/problem+json", ct)
	}

	problem := decodeProblem(t, rec)
	if problem.Type != "about:blank" || problem.Title != "Validation Failed" || problem.Status != http.StatusUnprocessableEntity {
		t.Errorf("validation problem = %+v", problem)
	}

	if problem.Code != errors.CodeInvalidArgument || problem.Kind != errors.KindInvalidArgument || problem.Retryable {
		t.Errorf("validation envelope = code/kind/retryable %q/%q/%v", problem.Code, problem.Kind, problem.Retryable)
	}

	if problem.Model != "Widget" || problem.Action != "store" || problem.Instance != "/widgets" {
		t.Errorf("validation problem context = %+v", problem)
	}

	if !strings.Contains(problem.Detail, "validation failed") {
		t.Errorf("validation detail = %q", problem.Detail)
	}

	fields := map[string]bool{}
	for _, field := range problem.Fields {
		fields[field.Field] = true
	}

	for _, want := range []string{"name", "price_cents", "status"} {
		if !fields[want] {
			t.Errorf("validation fields = %+v, want %q", problem.Fields, want)
		}
	}

	if repo.count("Create") != 0 {
		t.Errorf("Create calls = %d for invalid input, want 0", repo.count("Create"))
	}

	customRec := doRequest(srv, http.MethodPost, "/widgets/publish", fixture(t, "invalid_publish_request.json"), nil)
	if customRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid publish = %d, want 422: %s", customRec.Code, customRec.Body.String())
	}

	customProblem := decodeProblem(t, customRec)
	if customProblem.Action != "publish" || len(customProblem.Fields) == 0 || customProblem.Fields[0].Field != "channel" {
		t.Errorf("custom validation problem = %+v", customProblem)
	}
}

func TestAdapter_mapsTypedErrorsToProblemJSON(t *testing.T) {
	repo := newWidgetRepo()
	repo.setError("Get", errors.New(errors.CodeNotFound, "widget missing"))
	repo.setError("Create", errors.New(errors.CodeConflict, "duplicate widget"))

	catalog := newWidgetCatalog(t, repo, publishOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	notFoundRec := doRequest(srv, http.MethodGet, "/widgets/missing", nil, nil)
	if notFoundRec.Code != http.StatusNotFound {
		t.Fatalf("GET missing = %d, want 404: %s", notFoundRec.Code, notFoundRec.Body.String())
	}

	if ct := notFoundRec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("404 content type = %q", ct)
	}

	notFound := decodeProblem(t, notFoundRec)
	if notFound.Title != "Not Found" || notFound.Model != "Widget" || notFound.Action != "show" {
		t.Errorf("404 problem = %+v", notFound)
	}

	if !strings.Contains(notFound.Detail, "widget missing") {
		t.Errorf("404 detail = %q", notFound.Detail)
	}

	conflictRec := doRequest(srv, http.MethodPost, "/widgets", fixture(t, "store_request.json"), nil)
	if conflictRec.Code != http.StatusConflict {
		t.Fatalf("POST conflict = %d, want 409: %s", conflictRec.Code, conflictRec.Body.String())
	}

	conflict := decodeProblem(t, conflictRec)
	if conflict.Title != "Conflict" || conflict.Model != "Widget" || conflict.Action != "store" {
		t.Errorf("409 problem = %+v", conflict)
	}

	customRec := doRequest(srv, http.MethodPost, "/widgets/publish", fixture(t, "conflict_publish_request.json"), nil)
	if customRec.Code != http.StatusConflict {
		t.Fatalf("POST publish conflict = %d, want 409: %s", customRec.Code, customRec.Body.String())
	}

	customConflict := decodeProblem(t, customRec)
	if customConflict.Action != "publish" || customConflict.Title != "Conflict" {
		t.Errorf("custom 409 problem = %+v", customConflict)
	}
}

func TestAdapter_usesSharedWebErrorBoundaryForMappingAndReporting(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = Widget{ID: "w1", Name: "Sprocket", Status: "draft"}
	repo.setError("Get", errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1").
		WithInternal("warehouse_secret", "hunter2"))

	catalog := newWidgetCatalog(t, repo)
	adapter := newAdapter(t, catalog, modelhttp.Options{})

	var reports []web.ErrorReport
	srv := web.New(web.Options{
		DisableLogger:    true,
		DisableRequestID: true,
		ErrorMapping: map[errors.Code]web.ErrorMapping{
			"widget.out_of_stock": {Status: http.StatusGone, Title: "Out of Stock"},
		},
		ErrorReporter: func(report web.ErrorReport) {
			reports = append(reports, report)
		},
	})
	if err := adapter.Mount(srv); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	rec := doRequest(srv, http.MethodGet, "/widgets/w1", nil, map[string]string{echo.HeaderXRequestID: "model-req"})
	if rec.Code != http.StatusGone {
		t.Fatalf("GET /widgets/w1 = %d, want mapped 410: %s", rec.Code, rec.Body.String())
	}

	if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("content type = %q, want application/problem+json", ct)
	}

	problem := decodeProblem(t, rec)
	if problem.Title != "Out of Stock" || problem.Code != "widget.out_of_stock" || problem.Kind != errors.KindConflict {
		t.Errorf("problem = %+v", problem)
	}

	if problem.Model != "Widget" || problem.Action != "show" || !strings.Contains(problem.Detail, "insufficient stock for A-1") {
		t.Errorf("problem model/action/detail = %+v", problem)
	}

	if problem.Attrs["sku"] != "A-1" || problem.Instance != "/widgets/w1" || problem.RequestID != "model-req" {
		t.Errorf("problem context = %+v", problem)
	}

	if strings.Contains(rec.Body.String(), "hunter2") || strings.Contains(rec.Body.String(), "warehouse_secret") {
		t.Errorf("model problem leaked internal attrs: %s", rec.Body.String())
	}

	if len(reports) != 1 {
		t.Fatalf("reporter calls = %d, want 1", len(reports))
	}

	report := reports[0]
	if report.Problem.Status != http.StatusGone || report.Problem.Title != "Out of Stock" || report.Context.RequestID != "model-req" {
		t.Errorf("report = %+v", report)
	}

	if report.Envelope.Code != "widget.out_of_stock" || report.Envelope.Kind != errors.KindConflict {
		t.Errorf("report envelope = %+v", report.Envelope)
	}
}

func TestAdapter_coexistsWithRawEchoRoutesAndAuthMiddleware(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = Widget{ID: "w1", Name: "Sprocket", Status: "draft"}
	catalog := newWidgetCatalog(t, repo, publishOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{})

	srv := web.New(web.Options{DisableLogger: true})
	srv.Echo().GET("/raw", func(c *echo.Context) error {
		return c.String(http.StatusOK, "raw")
	})
	srv.Echo().GET("/raw-mw", func(c *echo.Context) error {
		return c.String(http.StatusOK, "raw-mw")
	}, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Raw-MW", "yes")

			return next(c)
		}
	})

	auth := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			token := c.Request().Header.Get("X-Token")
			if token == "" {
				return echo.NewHTTPError(http.StatusUnauthorized, "missing token")
			}

			req := c.Request()
			ctx := context.WithValue(req.Context(), actorContextKey{}, token)
			c.SetRequest(req.WithContext(ctx))

			return next(c)
		}
	}

	if err := adapter.Mount(srv, auth); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	rawRec := doRequest(srv, http.MethodGet, "/raw", nil, nil)
	if rawRec.Code != http.StatusOK || rawRec.Body.String() != "raw" {
		t.Errorf("raw route = %d %q", rawRec.Code, rawRec.Body.String())
	}

	rawMW := doRequest(srv, http.MethodGet, "/raw-mw", nil, nil)
	if rawMW.Code != http.StatusOK || rawMW.Header().Get("X-Raw-MW") != "yes" {
		t.Errorf("raw middleware route = %d header=%q", rawMW.Code, rawMW.Header().Get("X-Raw-MW"))
	}

	unauthorized := doRequest(srv, http.MethodGet, "/widgets/w1", nil, nil)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("model route without auth = %d, want 401", unauthorized.Code)
	}

	if repo.count("Get") != 0 {
		t.Errorf("repository Get called without auth: %d", repo.count("Get"))
	}

	authorized := doRequest(srv, http.MethodGet, "/widgets/w1", nil, map[string]string{"X-Token": "alice"})
	if authorized.Code != http.StatusOK {
		t.Fatalf("model route with auth = %d: %s", authorized.Code, authorized.Body.String())
	}

	publishRec := doRequest(srv, http.MethodPost, "/widgets/publish", fixture(t, "publish_request.json"), map[string]string{
		"X-Token":      "alice",
		"X-Request-Id": "req-ctx",
	})
	if publishRec.Code != http.StatusOK {
		t.Fatalf("publish with auth = %d: %s", publishRec.Code, publishRec.Body.String())
	}

	published := decodeMap(t, publishRec.Body.Bytes())
	if published["requested_by"] != "alice" {
		t.Errorf("publish context principal = %v, want alice", published["requested_by"])
	}
}

func TestAdapter_honoursActionDisablingAndSelection(t *testing.T) {
	t.Run("disabled model action is not exposed", testDisabledActionExposure)
	t.Run("adapter action whitelist filters routes and spec", testActionWhitelist)
	t.Run("custom actions with all defaults disabled", testCustomActionWithNoDefaults)
	t.Run("unknown selection fails startup", testUnknownSelectionFails)
	t.Run("model whitelist filters models", testModelWhitelist)
}

func testDisabledActionExposure(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, model.DisableActions(model.ActionDestroy))
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	doc := fetchSpec(t, srv, "/openapi.json")
	operations := getPath(t, doc, "paths", "/widgets/{widget_id}").(map[string]any)
	if _, ok := operations["delete"]; ok {
		t.Error("disabled destroy action appears in OpenAPI")
	}

	if _, ok := operations["get"]; !ok {
		t.Error("enabled show action missing from OpenAPI")
	}

	rec := doRequest(srv, http.MethodDelete, "/widgets/w1", nil, nil)
	if rec.Code < 400 {
		t.Errorf("DELETE disabled action = %d, want error status", rec.Code)
	}
}

func testActionWhitelist(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{
		Actions: map[string][]string{"Widget": {"index", "publish"}},
	})
	srv := newServer(t, adapter)

	doc := fetchSpec(t, srv, "/openapi.json")
	paths := getPath(t, doc, "paths").(map[string]any)

	if _, ok := paths["/widgets/{widget_id}"]; ok {
		t.Error("unselected path /widgets/{widget_id} present in spec")
	}

	collection := getPath(t, paths, "/widgets").(map[string]any)
	if _, ok := collection["post"]; ok {
		t.Error("unselected store action present in spec")
	}

	if _, ok := collection["get"]; !ok {
		t.Error("selected index action missing from spec")
	}

	if _, ok := paths["/widgets/publish"]; !ok {
		t.Error("selected custom action missing from spec")
	}

	rec := doRequest(srv, http.MethodGet, "/widgets", nil, nil)
	if rec.Code != http.StatusOK {
		t.Errorf("GET selected index = %d, want 200", rec.Code)
	}
}

func testCustomActionWithNoDefaults(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, model.WithoutCRUD(), publishOption())
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	doc := fetchSpec(t, srv, "/openapi.json")
	paths := getPath(t, doc, "paths").(map[string]any)
	if _, ok := paths["/widgets"]; ok {
		t.Error("CRUD path present when defaults disabled")
	}

	if _, ok := paths["/widgets/publish"]; !ok {
		t.Error("custom action path missing")
	}
}

func testUnknownSelectionFails(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, model.DisableActions(model.ActionDestroy))

	if _, err := modelhttp.New(catalog, modelhttp.Options{
		Actions: map[string][]string{"Widget": {"destroy"}},
	}); err == nil || !strings.Contains(err.Error(), "not enabled") {
		t.Errorf("disabled action selection error = %v", err)
	}

	if _, err := modelhttp.New(catalog, modelhttp.Options{Models: []string{"Missing"}}); err == nil {
		t.Error("unknown model selection did not fail")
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

	selected := newAdapter(t, catalog, modelhttp.Options{Models: []string{"Widget"}})
	selectedSrv := newServer(t, selected)
	doc := fetchSpec(t, selectedSrv, "/openapi.json")
	paths := getPath(t, doc, "paths").(map[string]any)

	if _, ok := paths["/customers/ping"]; ok {
		t.Error("unselected model path present in spec")
	}

	if _, ok := paths["/widgets/publish"]; !ok {
		t.Error("selected model path missing from spec")
	}
}

func TestAdapter_hasNoHumaDependencyOrDocsRoute(t *testing.T) {
	goMod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}

	goSum, err := os.ReadFile("../../go.sum")
	if err != nil {
		t.Fatalf("read go.sum: %v", err)
	}

	for _, data := range [][]byte{goMod, goSum} {
		lower := strings.ToLower(string(data))
		if strings.Contains(lower, "danielgtaylor/huma") || strings.Contains(lower, "huma/v") {
			t.Error("repository declares a Huma dependency")
		}
	}

	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo)
	adapter := newAdapter(t, catalog, modelhttp.Options{})
	srv := newServer(t, adapter)

	for _, path := range []string{"/docs", "/swagger", "/openapi/docs", "/openapi.json/docs"} {
		rec := doRequest(srv, http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}

	for _, route := range srv.Echo().Router().Routes() {
		lower := strings.ToLower(route.Path)
		if strings.Contains(lower, "docs") || strings.Contains(lower, "swagger") || strings.Contains(lower, "huma") {
			t.Errorf("unexpected docs route registered: %s %s", route.Method, route.Path)
		}
	}
}

var _ modelhttp.Server = (*web.Server)(nil)

type bareEchoServer struct {
	e *echo.Echo
}

func (s bareEchoServer) Echo() *echo.Echo { return s.e }

func TestAdapter_mountOnBareEchoUsesSharedProblemWriter(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo)
	adapter := newAdapter(t, catalog, modelhttp.Options{SpecPath: "-"})

	e := echo.New()
	if err := adapter.Mount(bareEchoServer{e: e}); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/widgets", bytes.NewReader([]byte(`{"name":`)))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bare echo invalid body status = %d, want 400", rec.Code)
	}

	if ct := rec.Header().Get(echo.HeaderContentType); !strings.HasPrefix(ct, echo.MIMEApplicationProblemJSON) {
		t.Errorf("bare echo content type = %q, want problem+json", ct)
	}

	problem := decodeProblem(t, rec)
	if problem.Code != "model.http.invalid_request" || problem.Kind != errors.KindInvalidArgument || problem.Status != http.StatusBadRequest {
		t.Errorf("bare echo problem = %+v", problem)
	}
}
