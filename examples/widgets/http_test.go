package main

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/model/http"
	"github.com/jordanbrauer/hex/webtest"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

func TestHTTP_modelActionsWorkEndToEnd(t *testing.T) {
	kernel := bootApp(t)
	client := webtest.New(t, kernel)

	t.Run("store creates widgets and hides secret fields", func(t *testing.T) {
		client.Post("/widgets", bytes.NewReader(fixture(t, "store_request.json")), "application/json").
			StatusIs(http.StatusCreated).
			BodyContains(`"id":"w1"`).
			BodyContains(`"name":"Sprocket"`).
			BodyContains(`"created_at"`)
		if strings.Contains(client.Body(), `"secret"`) || strings.Contains(client.Body(), "hidden-from-surfaces") {
			t.Fatalf("store response leaked hidden field: %s", client.Body())
		}

		client.Post("/widgets", bytes.NewReader(fixture(t, "store_second_request.json")), "application/json").
			StatusIs(http.StatusCreated)

		var stored map[string]any
		decodeJSON(t, []byte(client.Body()), &stored)
		if stored["id"] != "w2" || stored["name"] != "Gear" {
			t.Errorf("stored second widget = %v", stored)
		}
	})

	t.Run("index and show read from SQLite", func(t *testing.T) {
		client.Get("/widgets").StatusIs(http.StatusOK)

		var page struct {
			Items []map[string]any
			Total int
		}
		decodeJSON(t, []byte(client.Body()), &page)
		if len(page.Items) != 2 || page.Total != 2 {
			t.Fatalf("index returned %d widgets, want 2: %s", len(page.Items), client.Body())
		}

		client.Get("/widgets?filter.status=draft&sort=-price_cents&limit=1&offset=0").
			StatusIs(http.StatusOK)

		var filtered struct {
			Items  []map[string]any
			Total  int
			Limit  int
			Offset int
		}
		decodeJSON(t, []byte(client.Body()), &filtered)
		if filtered.Total != 2 || filtered.Limit != 1 || filtered.Offset != 0 ||
			len(filtered.Items) != 1 || filtered.Items[0]["id"] != "w1" {
			t.Fatalf("filtered index = %+v, want w1 on page 1 of 2", filtered)
		}

		client.Get("/widgets?filter.name=Gear").StatusIs(http.StatusOK)
		decodeJSON(t, []byte(client.Body()), &filtered)
		if filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0]["id"] != "w2" {
			t.Fatalf("name-filtered index = %+v, want w2", filtered)
		}

		client.Get("/widgets/w1").
			StatusIs(http.StatusOK).
			BodyContains(`"name":"Sprocket"`)

		client.Get("/widgets/missing").StatusIs(http.StatusNotFound)
	})

	t.Run("update preserves created_at and returns persisted row", func(t *testing.T) {
		client.Get("/widgets/w1").StatusIs(http.StatusOK)

		var before map[string]any
		decodeJSON(t, []byte(client.Body()), &before)

		result := patchJSON(t, client, "/widgets/w1", fixture(t, "update_request.json"))
		if result.status != http.StatusOK {
			t.Fatalf("PATCH /widgets/w1 = %d, want 200: %s", result.status, result.body)
		}

		var updated map[string]any
		decodeJSON(t, result.body, &updated)
		if updated["name"] != "Gear" || updated["price_cents"] != float64(1500) || updated["status"] != "draft" {
			t.Errorf("updated widget = %v", updated)
		}

		if updated["created_at"] != before["created_at"] {
			t.Errorf("created_at = %v, want preserved %v", updated["created_at"], before["created_at"])
		}
	})

	t.Run("custom publish action updates widgets", func(t *testing.T) {
		client.Post("/widgets/publish", bytes.NewReader(fixture(t, "publish_request.json")), "application/json").
			StatusIs(http.StatusOK).
			BodyContains(`"published":["w1"]`).
			BodyContains(`"channel":"email"`)

		client.Get("/widgets/w1").
			StatusIs(http.StatusOK).
			BodyContains(`"status":"published"`)
	})

	t.Run("conflict and rollback return problem+json and revert writes", func(t *testing.T) {
		conflict := requestJSON(t, client, http.MethodPost, "/widgets/publish", fixture(t, "publish_request.json"))
		if conflict.status != http.StatusConflict {
			t.Fatalf("publish conflict = %d, want 409: %s", conflict.status, conflict.body)
		}

		if !strings.HasPrefix(conflict.contentType, "application/problem+json") {
			t.Errorf("conflict content type = %q, want application/problem+json", conflict.contentType)
		}

		conflictProblem := decodeProblem(t, conflict.body)
		if conflictProblem.Status != http.StatusConflict || conflictProblem.Model != "Widget" || conflictProblem.Action != "publish" {
			t.Errorf("conflict problem = %+v", conflictProblem)
		}

		rollback := requestJSON(t, client, http.MethodPost, "/widgets/publish", fixture(t, "publish_rollback_request.json"))
		if rollback.status != http.StatusNotFound {
			t.Fatalf("publish rollback = %d, want 404: %s", rollback.status, rollback.body)
		}

		rollbackProblem := decodeProblem(t, rollback.body)
		if rollbackProblem.Status != http.StatusNotFound || rollbackProblem.Model != "Widget" || rollbackProblem.Action != "publish" {
			t.Errorf("rollback problem = %+v", rollbackProblem)
		}

		client.Get("/widgets/w2").
			StatusIs(http.StatusOK).
			BodyContains(`"status":"draft"`)
	})

	t.Run("validation failures return 422 problem+json with fields", func(t *testing.T) {
		invalid := requestJSON(t, client, http.MethodPost, "/widgets", fixture(t, "invalid_store_request.json"))
		if invalid.status != http.StatusUnprocessableEntity {
			t.Fatalf("invalid store = %d, want 422: %s", invalid.status, invalid.body)
		}

		if !strings.HasPrefix(invalid.contentType, "application/problem+json") {
			t.Errorf("validation content type = %q, want application/problem+json", invalid.contentType)
		}

		problem := decodeProblem(t, invalid.body)
		if problem.Model != "Widget" || problem.Action != "store" {
			t.Errorf("validation problem context = %+v", problem)
		}

		assertProblemFields(t, problem, "name", "price_cents", "status")

		invalidPublish := requestJSON(t, client, http.MethodPost, "/widgets/publish", fixture(t, "invalid_publish_request.json"))
		if invalidPublish.status != http.StatusUnprocessableEntity {
			t.Fatalf("invalid publish = %d, want 422: %s", invalidPublish.status, invalidPublish.body)
		}

		publishProblem := decodeProblem(t, invalidPublish.body)
		if publishProblem.Model != "Widget" || publishProblem.Action != "publish" {
			t.Errorf("publish validation context = %+v", publishProblem)
		}

		assertProblemFields(t, publishProblem, "widget_ids", "channel")
	})

	t.Run("destroy deletes the row", func(t *testing.T) {
		client.Delete("/widgets/w2").StatusIs(http.StatusNoContent)
		client.Get("/widgets/w2").StatusIs(http.StatusNotFound)
		client.Delete("/widgets/w2").StatusIs(http.StatusNotFound)
	})
}

func TestHTTP_hooksEmitAfterCommitAndAfterRollbackEvents(t *testing.T) {
	kernel := bootApp(t)

	var (
		mu        sync.Mutex
		committed []string
		rolled    []string
		rollErr   error
	)

	kernel.On(widget.EventCommitted, func(data ...any) error {
		action, _ := data[0].(string)

		mu.Lock()
		committed = append(committed, action)
		mu.Unlock()

		return nil
	})
	kernel.On(widget.EventRolledBack, func(data ...any) error {
		action, _ := data[0].(string)
		err, _ := data[1].(error)

		mu.Lock()
		rolled = append(rolled, action)
		rollErr = err
		mu.Unlock()

		return nil
	})

	client := webtest.New(t, kernel)

	client.Post("/widgets", bytes.NewReader(fixture(t, "store_request.json")), "application/json").
		StatusIs(http.StatusCreated)
	client.Post("/widgets", bytes.NewReader(fixture(t, "store_second_request.json")), "application/json").
		StatusIs(http.StatusCreated)

	client.Post("/widgets/publish", bytes.NewReader(fixture(t, "publish_rollback_request.json")), "application/json").
		StatusIs(http.StatusNotFound)

	mu.Lock()
	defer mu.Unlock()

	if !contains(committed, "store") {
		t.Errorf("committed events = %v, want store", committed)
	}

	if !contains(rolled, "publish") {
		t.Errorf("rolled back events = %v, want publish", rolled)
	}

	if rollErr == nil {
		t.Error("after_rollback event carried nil error")
	}
}

func TestHTTP_openAPI31IsGeneratedFromModelMetadata(t *testing.T) {
	kernel := bootApp(t)
	client := webtest.New(t, kernel)

	spec := requestJSON(t, client, http.MethodGet, "/openapi.json", nil)
	if spec.status != http.StatusOK {
		t.Fatalf("GET /openapi.json = %d, want 200: %s", spec.status, spec.body)
	}

	if !strings.HasPrefix(spec.contentType, "application/json") {
		t.Errorf("spec content type = %q, want application/json", spec.contentType)
	}

	body := string(spec.body)
	if strings.Contains(strings.ToLower(body), "huma") {
		t.Error("OpenAPI document mentions Huma; the spec must be generated programmatically")
	}

	var doc map[string]any
	decodeJSON(t, spec.body, &doc)

	if doc["openapi"] != "3.1.0" {
		t.Fatalf("openapi = %v, want 3.1.0", doc["openapi"])
	}

	paths := mapValue(t, doc, "paths")
	for _, path := range []string{"/widgets", "/widgets/{id}", "/widgets/publish"} {
		if _, ok := paths[path]; !ok {
			t.Errorf("paths missing %q", path)
		}
	}

	schemas := mapValue(t, mapValue(t, doc, "components"), "schemas")
	for _, name := range []string{"Widget", "WidgetInput", "PublishInput", "PublishOutput", "Problem", "FieldError"} {
		if _, ok := schemas[name]; !ok {
			t.Errorf("components.schemas missing %q", name)
		}
	}

	widgetProps := mapValue(t, mapValue(t, schemas, "Widget"), "properties")
	if _, ok := widgetProps["secret"]; ok {
		t.Error("Widget schema leaked hidden secret field")
	}

	statusSchema := mapValue(t, widgetProps, "status")
	enumValues, ok := statusSchema["enum"].([]any)
	if !ok || len(enumValues) != 2 {
		t.Errorf("status schema enum = %v, want draft/published", statusSchema["enum"])
	}

	publishOperation := mapValue(t, mapValue(t, paths, "/widgets/publish"), "post")
	if publishOperation["operationId"] != "Widget_publish" {
		t.Errorf("publish operationId = %v, want Widget_publish", publishOperation["operationId"])
	}
}

func assertProblemFields(t *testing.T, problem modelhttp.Problem, names ...string) {
	t.Helper()

	if len(problem.Fields) == 0 {
		t.Fatalf("problem has no fields: %+v", problem)
	}

	seen := make(map[string]bool, len(problem.Fields))
	for _, field := range problem.Fields {
		seen[field.Field] = true
	}

	for _, name := range names {
		if !seen[name] {
			t.Errorf("problem fields %+v missing %q", problem.Fields, name)
		}
	}
}

func mapValue(t *testing.T, object map[string]any, key string) map[string]any {
	t.Helper()

	value, ok := object[key]
	if !ok {
		t.Fatalf("missing key %q in %v", key, object)
	}

	typed, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("key %q = %T, want object", key, value)
	}

	return typed
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}
