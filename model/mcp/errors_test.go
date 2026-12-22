package modelmcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
	modelmcp "github.com/jordanbrauer/hex/model/mcp"
)

func TestAdapter_toolErrorsUseStructuredErrorEnvelope(t *testing.T) {
	t.Run("validation errors carry code kind fields and model action", testMCPValidationEnvelope)
	t.Run("not-found errors preserve app code attrs and details", testMCPNotFoundEnvelope)
	t.Run("custom canonical conflict preserves fields attrs details and retryable", testMCPCustomConflictEnvelope)
	t.Run("hook failures preserve model action and roll back", testMCPHookFailureEnvelope)
	t.Run("policy denials preserve forbidden shape", testMCPPolicyDenialEnvelope)
	t.Run("bind failures normalize to invalid_argument", testMCPBindEnvelope)
	t.Run("plain errors and panics normalize to generic internal", testMCPInternalEnvelope)
}

func testMCPValidationEnvelope(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newWidgetCatalog(t, repo, publishOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	res := callTool(t, client, "widget_store", fixtureArgs(t, "invalid_store_arguments.json"))
	payload := decodeErrorPayload(t, res)

	if payload["code"] != string(errors.CodeInvalidArgument) || payload["kind"] != string(errors.KindInvalidArgument) {
		t.Errorf("code/kind = %v/%v, want invalid_argument/invalid_argument", payload["code"], payload["kind"])
	}

	if message, _ := payload["message"].(string); !strings.Contains(message, "model Widget action store") ||
		!strings.Contains(message, "validation failed") {
		t.Errorf("message = %v, want model/action and validation context", payload["message"])
	}

	if payload["model"] != "Widget" || payload["action"] != "store" {
		t.Errorf("model/action = %v/%v, want Widget/store", payload["model"], payload["action"])
	}

	fields, ok := payload["fields"].([]any)
	if !ok || len(fields) != 3 {
		t.Fatalf("fields = %v, want 3 entries", payload["fields"])
	}

	names := map[string]bool{}
	for _, item := range fields {
		field, _ := item.(map[string]any)
		names[fmt.Sprint(field["field"])] = true
	}

	for _, want := range []string{"name", "price_cents", "status"} {
		if !names[want] {
			t.Errorf("fields = %v, missing %q", fields, want)
		}
	}

	if payload["retryable"] != false {
		t.Errorf("retryable = %v, want false", payload["retryable"])
	}
}

func testMCPNotFoundEnvelope(t *testing.T) {
	repo := newWidgetRepo()
	repo.setError("Get", errors.NotFound("widget.not_found", "widget {id} missing").
		With("id", "missing").
		WithDetail("hint", "check the id"))

	catalog := newWidgetCatalog(t, repo)
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	payload := decodeErrorPayload(t, callTool(t, client, "widget_show", map[string]any{"widget_id": "missing"}))

	if payload["code"] != "widget.not_found" || payload["kind"] != string(errors.KindNotFound) {
		t.Errorf("code/kind = %v/%v, want widget.not_found/not_found", payload["code"], payload["kind"])
	}

	if message, _ := payload["message"].(string); !strings.Contains(message, "model Widget action show") ||
		!strings.Contains(message, "widget missing missing") {
		t.Errorf("message = %v", payload["message"])
	}

	attrs, _ := payload["attrs"].(map[string]any)
	if attrs["id"] != "missing" {
		t.Errorf("attrs = %v, want id=missing", payload["attrs"])
	}

	details, _ := payload["details"].(map[string]any)
	if details["hint"] != "check the id" {
		t.Errorf("details = %v, want hint", payload["details"])
	}

	if payload["model"] != "Widget" || payload["action"] != "show" {
		t.Errorf("model/action = %v/%v, want Widget/show", payload["model"], payload["action"])
	}
}

func structuredErrorOption() model.Option {
	return model.WithAction(model.ActionSpec[PublishInput, PublishOutput]{
		Name: "reserve",
		Handler: func(context.Context, PublishInput) (PublishOutput, error) {
			return PublishOutput{}, errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
				With("sku", "A-1", "requested", 3, "available", 1).
				WithFields(errors.FieldError{
					Field:   "sku",
					Path:    []string{"items", "sku"},
					Code:    "min",
					Message: "must order at least one",
				}).
				WithDetail("warehouse", "west").
				WithInternal("secret_token", "hunter2").
				Retryable(true).
				Wrap(fmt.Errorf("reservation failed"))
		},
	})
}

func testMCPCustomConflictEnvelope(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo(), structuredErrorOption())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	res := callTool(t, client, "widget_reserve", fixtureArgs(t, "publish_arguments.json"))
	payload := decodeErrorPayload(t, res)

	if payload["code"] != "widget.out_of_stock" || payload["kind"] != string(errors.KindConflict) {
		t.Errorf("code/kind = %v/%v, want widget.out_of_stock/conflict", payload["code"], payload["kind"])
	}

	if message, _ := payload["message"].(string); message != "model Widget action reserve: insufficient stock for A-1" {
		t.Errorf("message = %q", payload["message"])
	}

	if payload["retryable"] != true {
		t.Errorf("retryable = %v, want explicit true", payload["retryable"])
	}

	attrs, _ := payload["attrs"].(map[string]any)
	if attrs["sku"] != "A-1" || attrs["requested"] != float64(3) || attrs["available"] != float64(1) {
		t.Errorf("attrs = %v", payload["attrs"])
	}

	details, _ := payload["details"].(map[string]any)
	if details["warehouse"] != "west" {
		t.Errorf("details = %v", payload["details"])
	}

	if payload["model"] != "Widget" || payload["action"] != "reserve" {
		t.Errorf("model/action = %v/%v, want Widget/reserve", payload["model"], payload["action"])
	}

	fields, _ := payload["fields"].([]any)
	if len(fields) != 1 {
		t.Fatalf("fields = %v, want 1", payload["fields"])
	}

	field, _ := fields[0].(map[string]any)
	if field["field"] != "sku" || field["code"] != "min" || field["message"] != "must order at least one" {
		t.Errorf("field = %v", field)
	}

	for _, leaked := range []string{"hunter2", "secret_token", "reservation failed", "cause", "stack"} {
		if strings.Contains(resultText(t, res), leaked) {
			t.Errorf("tool error leaked %q: %s", leaked, resultText(t, res))
		}
	}
}

func testMCPHookFailureEnvelope(t *testing.T) {
	repo := newTransactionalWidgetRepo()
	hookErr := errors.Unavailable("widget.hook_unavailable", "hook unavailable for {operation}").
		With("operation", "create")

	catalog := newWidgetCatalog(t, repo, model.WithHooks(model.Hooks{
		BeforeCreate: func(context.Context, *model.HookCall) error { return hookErr },
	}))

	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	payload := decodeErrorPayload(t, callTool(t, client, "widget_store", fixtureArgs(t, "store_arguments.json")))

	if payload["code"] != "widget.hook_unavailable" || payload["kind"] != string(errors.KindUnavailable) {
		t.Errorf("code/kind = %v/%v, want widget.hook_unavailable/unavailable", payload["code"], payload["kind"])
	}

	if payload["retryable"] != true {
		t.Errorf("retryable = %v, want unavailable default true", payload["retryable"])
	}

	attrs, _ := payload["attrs"].(map[string]any)
	if attrs["operation"] != "create" {
		t.Errorf("attrs = %v", payload["attrs"])
	}

	if payload["model"] != "Widget" || payload["action"] != "store" {
		t.Errorf("model/action = %v/%v, want Widget/store", payload["model"], payload["action"])
	}

	if repo.count("Create") != 0 {
		t.Errorf("Create calls = %d, want 0 after before hook failure", repo.count("Create"))
	}

	_, commits, rollbacks := repo.counts()
	if commits != 0 || rollbacks != 1 {
		t.Errorf("tx commits/rollbacks = %d/%d, want 0/1", commits, rollbacks)
	}
}

func testMCPPolicyDenialEnvelope(t *testing.T) {
	repo := newWidgetRepo()
	policy := model.PolicyFunc(func(context.Context, model.PolicyRequest) error {
		return errors.Forbidden("widget.denied", "denied by policy").With("reason", "role")
	})

	catalog := newWidgetCatalog(t, repo, model.WithPolicy(policy))
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	payload := decodeErrorPayload(t, callTool(t, client, "widget_show", map[string]any{"widget_id": "w1"}))

	if payload["code"] != "widget.denied" || payload["kind"] != string(errors.KindForbidden) {
		t.Errorf("code/kind = %v/%v, want widget.denied/forbidden", payload["code"], payload["kind"])
	}

	attrs, _ := payload["attrs"].(map[string]any)
	if attrs["reason"] != "role" {
		t.Errorf("attrs = %v", payload["attrs"])
	}

	if payload["model"] != "Widget" || payload["action"] != "show" {
		t.Errorf("model/action = %v/%v, want Widget/show", payload["model"], payload["action"])
	}

	if repo.count("Get") != 0 {
		t.Errorf("Get calls = %d, want 0 after policy denial", repo.count("Get"))
	}
}

func testMCPBindEnvelope(t *testing.T) {
	catalog := newWidgetCatalog(t, newWidgetRepo())
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	payload := decodeErrorPayload(t, callTool(t, client, "widget_show", map[string]any{"widget_id": 42}))

	if payload["code"] != string(errors.CodeInvalidArgument) || payload["kind"] != string(errors.KindInvalidArgument) {
		t.Errorf("code/kind = %v/%v, want invalid_argument/invalid_argument", payload["code"], payload["kind"])
	}

	if message, _ := payload["message"].(string); !strings.Contains(message, "invalid arguments") ||
		!strings.Contains(message, "widget_id") || !strings.Contains(message, "want string") {
		t.Errorf("message = %v", payload["message"])
	}

	if payload["model"] != "Widget" || payload["action"] != "show" {
		t.Errorf("model/action = %v/%v, want Widget/show", payload["model"], payload["action"])
	}

	badFilter := decodeErrorPayload(t, callTool(t, client, "widget_index", map[string]any{
		"filters": map[string]any{"secret": "x"},
	}))
	if badFilter["code"] != string(errors.CodeInvalidArgument) ||
		!strings.Contains(badFilter["message"].(string), "not allowlisted") {
		t.Errorf("bad filter payload = %v, want invalid_argument allowlist error", badFilter)
	}

	badSort := decodeErrorPayload(t, callTool(t, client, "widget_index", map[string]any{
		"sorts": []any{"secret"},
	}))
	if badSort["code"] != string(errors.CodeInvalidArgument) ||
		!strings.Contains(badSort["message"].(string), "not allowlisted") {
		t.Errorf("bad sort payload = %v, want invalid_argument allowlist error", badSort)
	}

	badInclude := decodeErrorPayload(t, callTool(t, client, "widget_show", map[string]any{
		"widget_id": "w1",
		"include":   []any{"missing"},
	}))
	if badInclude["code"] != string(errors.CodeInvalidArgument) ||
		!strings.Contains(badInclude["message"].(string), "missing") {
		t.Errorf("bad include payload = %v, want invalid_argument include error", badInclude)
	}
}

func panicOption() model.Option {
	return model.WithAction(model.ActionSpec[struct{}, struct{}]{
		Name: "panic",
		Handler: func(context.Context, struct{}) (struct{}, error) {
			panic("boom with secret hunter2")
		},
	})
}

func testMCPInternalEnvelope(t *testing.T) {
	t.Run("plain repository error", func(t *testing.T) {
		repo := newWidgetRepo()
		repo.setError("Get", fmt.Errorf("database password is hunter2"))

		catalog := newWidgetCatalog(t, repo)
		srv := newMCP()
		mountAdapter(t, srv, catalog, modelmcp.Options{})
		client := connect(t, srv)

		res := callTool(t, client, "widget_show", map[string]any{"widget_id": "w1"})
		payload := decodeErrorPayload(t, res)

		if payload["code"] != string(errors.CodeInternal) || payload["kind"] != string(errors.KindInternal) {
			t.Errorf("code/kind = %v/%v, want internal/internal", payload["code"], payload["kind"])
		}

		if payload["message"] != errors.DefaultInternalMessage {
			t.Errorf("message = %v, want generic internal", payload["message"])
		}

		if payload["model"] != "Widget" || payload["action"] != "show" {
			t.Errorf("model/action = %v/%v, want Widget/show", payload["model"], payload["action"])
		}

		if strings.Contains(resultText(t, res), "hunter2") {
			t.Errorf("plain error leaked cause: %s", resultText(t, res))
		}
	})

	t.Run("action panic recovered", func(t *testing.T) {
		catalog := newWidgetCatalog(t, newWidgetRepo(), panicOption())
		srv := newMCP()
		mountAdapter(t, srv, catalog, modelmcp.Options{})
		client := connect(t, srv)

		res := callTool(t, client, "widget_panic", nil)
		payload := decodeErrorPayload(t, res)

		if payload["code"] != string(errors.CodeInternal) || payload["kind"] != string(errors.KindInternal) {
			t.Errorf("code/kind = %v/%v, want internal/internal", payload["code"], payload["kind"])
		}

		if payload["message"] != errors.DefaultInternalMessage {
			t.Errorf("message = %v, want generic internal", payload["message"])
		}

		if payload["model"] != "Widget" || payload["action"] != "panic" {
			t.Errorf("model/action = %v/%v, want Widget/panic", payload["model"], payload["action"])
		}

		raw := resultText(t, res)
		if strings.Contains(raw, "hunter2") || strings.Contains(raw, "goroutine") {
			t.Errorf("panic error leaked local detail: %s", raw)
		}
	})
}

func TestAdapter_toolErrorPayloadShapeIsClientSafe(t *testing.T) {
	repo := newWidgetRepo()
	repo.setError("Get", errors.NotFound("widget.not_found", "widget missing"))
	catalog := newWidgetCatalog(t, repo)
	srv := newMCP()
	mountAdapter(t, srv, catalog, modelmcp.Options{})
	client := connect(t, srv)

	res := callTool(t, client, "widget_show", map[string]any{"widget_id": "w1"})
	payload := decodeErrorPayload(t, res)

	allowed := map[string]bool{
		"code": true, "kind": true, "message": true, "fields": true,
		"attrs": true, "details": true, "retryable": true,
		"model": true, "action": true,
	}

	for key := range payload {
		if !allowed[key] {
			t.Errorf("tool error payload has unexpected key %q: %v", key, payload)
		}
	}

	if len(res.Content) != 1 {
		t.Fatalf("content count = %d, want one JSON fallback text block", len(res.Content))
	}

	if _, err := json.Marshal(payload); err != nil {
		t.Errorf("payload is not JSON serializable: %v", err)
	}
}
