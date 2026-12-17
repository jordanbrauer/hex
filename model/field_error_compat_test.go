package model_test

import (
	"context"
	"encoding/json"
	stdErrors "errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

func acceptModelField(field model.FieldError) model.FieldError { return field }

func acceptCanonicalField(field errors.FieldError) errors.FieldError { return field }

func TestModelError_preservesCanonicalMetadataInEnvelope(t *testing.T) {
	repo := newRecordRepo()
	outOfStock := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")
	repo.methodErrs["Get"] = outOfStock.
		With("sku", "A-1", "requested", 3).
		WithDetail("warehouse", "west")

	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionShow,
		Input:  "missing",
	})
	if err == nil {
		t.Fatal("expected repository error")
	}

	if !errors.Is(err, outOfStock) {
		t.Error("errors.Is(model error, canonical sentinel) = false")
	}

	modelErr := modelErrorFrom(t, err)
	if got := modelErr.PublicMessage(); got != "model Record action show: insufficient stock for A-1" {
		t.Errorf("PublicMessage = %q", got)
	}

	env := errors.EnvelopeOf(err)
	if env.Code != "widget.out_of_stock" || env.Kind != errors.KindConflict {
		t.Errorf("envelope code/kind = %q/%q", env.Code, env.Kind)
	}

	if env.Message != "model Record action show: insufficient stock for A-1" {
		t.Errorf("envelope message = %q", env.Message)
	}

	if env.Attrs["sku"] != "A-1" || env.Attrs["requested"] != 3 {
		t.Errorf("envelope attrs = %#v", env.Attrs)
	}

	if env.Details["warehouse"] != "west" {
		t.Errorf("envelope details = %#v", env.Details)
	}

	if env.Retryable {
		t.Error("conflict envelope retryable = true")
	}
}

func TestModelError_causeWrappedCanonicalKeepsPublicMessage(t *testing.T) {
	repo := newRecordRepo()
	outOfStock := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")
	repo.methodErrs["Get"] = fmt.Errorf("load: %w", outOfStock.With("sku", "A-1"))

	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionShow,
		Input:  "missing",
	})
	if err == nil {
		t.Fatal("expected repository error")
	}

	if !strings.Contains(err.Error(), "load:") {
		t.Errorf("local Error = %q, want wrapper context", err.Error())
	}

	modelErr := modelErrorFrom(t, err)
	if got := modelErr.PublicMessage(); got != "model Record action show: insufficient stock for A-1" {
		t.Errorf("PublicMessage = %q, want canonical public message without wrapper", got)
	}

	env := errors.EnvelopeOf(err)
	if env.Message != "model Record action show: insufficient stock for A-1" {
		t.Errorf("envelope message = %q", env.Message)
	}

	if strings.Contains(env.Message, "load:") {
		t.Errorf("envelope message leaked wrapper context: %q", env.Message)
	}

	if env.Kind != errors.KindConflict || env.Attrs["sku"] != "A-1" {
		t.Errorf("envelope metadata = %#v", env)
	}
}

type curatedActionError struct{}

func (e *curatedActionError) Error() string         { return "secret detail hunter2" }
func (e *curatedActionError) Code() errors.Code     { return "widget.secret" }
func (e *curatedActionError) Kind() errors.Kind     { return errors.KindRateLimited }
func (e *curatedActionError) PublicMessage() string { return "slow down" }
func (e *curatedActionError) IsRetryable() bool     { return false }

func TestModelError_customTypedErrorKeepsCuratedEnvelope(t *testing.T) {
	repo := newRecordRepo()
	repo.methodErrs["Get"] = &curatedActionError{}

	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionShow,
		Input:  "missing",
	})
	if err == nil {
		t.Fatal("expected repository error")
	}

	if !strings.Contains(err.Error(), "hunter2") {
		t.Errorf("local Error = %q, want full detail for logs", err.Error())
	}

	env := errors.EnvelopeOf(err)
	if env.Code != "widget.secret" || env.Kind != errors.KindRateLimited {
		t.Errorf("envelope code/kind = %q/%q", env.Code, env.Kind)
	}

	if env.Message != "model Record action show: slow down" {
		t.Errorf("envelope message = %q, want curated public message", env.Message)
	}

	if env.Retryable {
		t.Error("envelope retryable = true, want preserved explicit false")
	}

	raw, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		t.Fatalf("json.Marshal(env): %v", marshalErr)
	}

	if strings.Contains(string(raw), "hunter2") {
		t.Errorf("envelope leaked secret detail: %s", raw)
	}
}

func TestModelError_plainCauseNormalizesToInternalEnvelope(t *testing.T) {
	repo := newRecordRepo()
	repo.methodErrs["Get"] = stdErrors.New("database password is hunter2")

	dispatcher := newRecordDispatcher(t, model.Define[Record](model.WithRepository(repo)))

	_, err := dispatcher.Invoke(context.Background(), model.Invocation{
		Model:  "Record",
		Action: model.ActionShow,
		Input:  "missing",
	})
	if err == nil {
		t.Fatal("expected repository error")
	}

	if !strings.Contains(err.Error(), "hunter2") {
		t.Errorf("local error = %q, want full cause for logs", err.Error())
	}

	env := errors.EnvelopeOf(err)
	if env.Code != errors.CodeInternal || env.Kind != errors.KindInternal {
		t.Errorf("envelope code/kind = %q/%q", env.Code, env.Kind)
	}

	if env.Message != errors.DefaultInternalMessage {
		t.Errorf("envelope message = %q, want generic internal", env.Message)
	}

	raw, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		t.Fatalf("json.Marshal(env): %v", marshalErr)
	}

	if strings.Contains(string(raw), "hunter2") {
		t.Errorf("envelope leaked plain cause: %s", raw)
	}
}

func TestFieldError_isSharedWithCanonicalErrorsPackage(t *testing.T) {
	canonical := errors.FieldError{
		Field:   "name",
		Path:    []string{"profile", "name"},
		Code:    "required",
		Message: "name is required",
	}

	modelField := acceptModelField(canonical)
	canonicalField := acceptCanonicalField(modelField)

	if reflect.TypeOf(model.FieldError{}) != reflect.TypeOf(errors.FieldError{}) {
		t.Fatalf("model.FieldError (%T) and errors.FieldError (%T) are different types",
			model.FieldError{}, errors.FieldError{})
	}

	if !reflect.DeepEqual(canonicalField, canonical) {
		t.Errorf("round-trip FieldError = %#v, want %#v", canonicalField, canonical)
	}

	raw, err := json.Marshal(modelField)
	if err != nil {
		t.Fatalf("json.Marshal(model.FieldError): %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	for _, key := range []string{"field", "path", "code", "message"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("JSON shape missing %q: %s", key, raw)
		}
	}
}
