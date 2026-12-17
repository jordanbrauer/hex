package errors_test

import (
	"encoding/json"
	stdErrors "errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/errors"
)

func TestEnvelope_projectsOnlyWireSafeFields(t *testing.T) {
	cause := stdErrors.New("database password is hunter2")
	when := time.Date(2026, 12, 17, 12, 30, 0, 0, time.UTC)

	err := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1", "requested", 3, "available", 1, "took", 1500*time.Millisecond).
		WithInternal("credential", "token-123").
		WithFields(errors.FieldError{
			Field:   "sku",
			Path:    []string{"items", "sku"},
			Code:    "min",
			Message: "must order at least one",
		}).
		WithDetails(map[string]any{
			"hint":   "retry later",
			"when":   when,
			"nested": map[string]any{"ok": true},
		}).
		Wrap(cause)

	env := err.Envelope()
	if env.Code != "widget.out_of_stock" || env.Kind != errors.KindConflict {
		t.Errorf("envelope code/kind = %q/%q", env.Code, env.Kind)
	}

	if env.Message != "insufficient stock for A-1" {
		t.Errorf("envelope message = %q", env.Message)
	}

	if env.Retryable {
		t.Error("conflict envelope retryable = true, want false")
	}

	if len(env.Fields) != 1 || env.Fields[0].Field != "sku" {
		t.Errorf("envelope fields = %#v", env.Fields)
	}

	if env.Attrs["sku"] != "A-1" || env.Attrs["requested"] != 3 {
		t.Errorf("envelope attrs = %#v", env.Attrs)
	}

	if _, leaked := env.Attrs["credential"]; leaked {
		t.Errorf("envelope attrs leaked internal attr: %#v", env.Attrs)
	}

	if env.Details["hint"] != "retry later" {
		t.Errorf("envelope details = %#v", env.Details)
	}

	if env.Details["when"] != "2026-12-17T12:30:00Z" {
		t.Errorf("envelope time detail = %#v, want RFC3339", env.Details["when"])
	}

	raw, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		t.Fatalf("json.Marshal(env): %v", marshalErr)
	}

	text := string(raw)
	for _, leaked := range []string{"hunter2", "token-123", "credential", "cause", "stack"} {
		if strings.Contains(text, leaked) {
			t.Errorf("envelope JSON leaked %q: %s", leaked, text)
		}
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(env): %v", err)
	}

	allowed := map[string]bool{
		"code": true, "kind": true, "message": true, "fields": true,
		"attrs": true, "details": true, "retryable": true,
	}

	for key := range decoded {
		if !allowed[key] {
			t.Errorf("envelope JSON has unexpected key %q", key)
		}
	}

	mapJSON, mapErr := json.Marshal(env.Map())
	if mapErr != nil {
		t.Fatalf("json.Marshal(env.Map()): %v", mapErr)
	}

	var mapDecoded map[string]any
	if err := json.Unmarshal(mapJSON, &mapDecoded); err != nil {
		t.Fatalf("json.Unmarshal(env.Map()): %v", err)
	}

	if !reflect.DeepEqual(mapDecoded, decoded) {
		t.Errorf("Map() JSON = %s, want equivalent struct JSON %s", mapJSON, text)
	}
}

func TestEnvelope_internalErrorsHideMessageAttrsDetailsAndFields(t *testing.T) {
	cause := stdErrors.New("connect refused to secret-host")
	err := errors.Internal("db.down", "database password is hunter2").
		With("dsn", "postgres://user:pass@secret-host/db").
		WithDetail("host", "secret-host").
		WithFields(errors.FieldError{Field: "dsn", Code: "invalid", Message: "secret field"}).
		Wrap(cause)

	env := errors.EnvelopeOf(err)
	if env.Code != "db.down" || env.Kind != errors.KindInternal {
		t.Errorf("envelope code/kind = %q/%q", env.Code, env.Kind)
	}

	if env.Message != errors.DefaultInternalMessage {
		t.Errorf("envelope message = %q, want %q", env.Message, errors.DefaultInternalMessage)
	}

	if len(env.Attrs) != 0 || len(env.Details) != 0 || len(env.Fields) != 0 {
		t.Errorf("internal envelope leaked metadata: %#v", env)
	}

	raw, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		t.Fatalf("json.Marshal(env): %v", marshalErr)
	}

	for _, leaked := range []string{"hunter2", "secret-host", "secret field", "connect refused"} {
		if strings.Contains(string(raw), leaked) {
			t.Errorf("internal envelope leaked %q: %s", leaked, raw)
		}
	}
}

func TestEnvelope_internalPublicOverrideCanExposeCuratedMessage(t *testing.T) {
	err := errors.Internal("db.down", "database unavailable").
		With("region", "us-east").
		Public()

	env := err.Envelope()
	if env.Message != "database unavailable" {
		t.Errorf("message = %q", env.Message)
	}

	if env.Attrs["region"] != "us-east" {
		t.Errorf("attrs = %#v", env.Attrs)
	}

	if env.Kind != errors.KindInternal {
		t.Errorf("kind = %q, want internal", env.Kind)
	}
}

func TestEnvelope_publicMessageNeverUsesInternalAttrs(t *testing.T) {
	err := errors.Conflict("app.secret", "token was {token}").
		WithInternal("token", "hunter2")

	if got := err.Error(); got != "token was hunter2" {
		t.Errorf("local Error = %q, want internal attr available locally", got)
	}

	env := err.Envelope()
	if env.Message != "token was {token}" {
		t.Errorf("public envelope message = %q, want internal placeholder preserved", env.Message)
	}

	raw, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		t.Fatalf("json.Marshal(env): %v", marshalErr)
	}

	if strings.Contains(string(raw), "hunter2") {
		t.Errorf("public envelope leaked internal attr through message: %s", raw)
	}

	if len(env.Attrs) != 0 {
		t.Errorf("public envelope attrs = %#v, want no internal attr", env.Attrs)
	}
}

func TestEnvelope_preservesFieldsThroughWrapping(t *testing.T) {
	err := errors.Invalid("widget.invalid", "validation failed").
		WithFields(errors.FieldError{
			Field:   "name",
			Path:    []string{"name"},
			Code:    "required",
			Message: "name is required",
		})

	wrapped := errors.Join(stdErrors.New("plain"), err)
	if !errors.Is(wrapped, err) {
		t.Fatal("wrapped Join did not preserve canonical error")
	}

	env := errors.EnvelopeOf(err)
	if len(env.Fields) != 1 || env.Fields[0].Path[0] != "name" {
		t.Errorf("envelope fields = %#v", env.Fields)
	}

	if env.Fields[0].Message != "name is required" {
		t.Errorf("envelope field message = %q", env.Fields[0].Message)
	}
}

type publicMessageError struct {
	message string
	cause   error
}

func (e *publicMessageError) Error() string         { return e.message }
func (e *publicMessageError) Code() errors.Code     { return errors.CodeConflict }
func (e *publicMessageError) Unwrap() error         { return e.cause }
func (e *publicMessageError) PublicMessage() string { return e.message }

func TestEnvelope_customPublicMessageIsRecognizedThroughWrapping(t *testing.T) {
	custom := &publicMessageError{message: "curated public message"}
	wrapped := stdErrors.Join(stdErrors.New("plain"), custom)

	env := errors.EnvelopeOf(wrapped)
	if env.Message != "curated public message" {
		t.Errorf("envelope message = %q", env.Message)
	}
}

func TestEnvelope_publicMessageFallbackForEmptyTemplateWrapper(t *testing.T) {
	canonical := errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1")

	wrapped := errors.Wrap(fmt.Errorf("load: %w", canonical), canonical, "")
	if got := wrapped.Error(); got != "load: insufficient stock for A-1" {
		t.Errorf("local Error = %q, want wrapper context included", got)
	}

	if got := wrapped.PublicMessage(); got != "insufficient stock for A-1" {
		t.Errorf("PublicMessage = %q, want canonical public message via cause fallback", got)
	}

	env := wrapped.Envelope()
	if env.Message != "insufficient stock for A-1" {
		t.Errorf("envelope message = %q", env.Message)
	}

	if env.Attrs["sku"] != "A-1" || env.Kind != errors.KindConflict {
		t.Errorf("envelope metadata = %#v", env)
	}

	if strings.Contains(env.Message, "load:") {
		t.Errorf("envelope message leaked wrapper context: %q", env.Message)
	}
}

func TestEnvelope_nilAndUnknownErrorsAreSafe(t *testing.T) {
	if env := errors.EnvelopeOf(nil); !reflect.DeepEqual(env, errors.ErrorEnvelope{}) {
		t.Errorf("EnvelopeOf(nil) = %#v, want zero envelope", env)
	}

	if env := errors.Envelope(nil); !reflect.DeepEqual(env, errors.ErrorEnvelope{}) {
		t.Errorf("Envelope(nil) = %#v, want zero envelope", env)
	}

	nilWrapped := errors.Wrap(nil, nil, "message")
	if nilWrapped.Kind() != errors.KindInternal || nilWrapped.Visibility() != errors.VisibilityInternal {
		t.Errorf("Wrap(nil, nil) kind/visibility = %q/%q, want internal/internal",
			nilWrapped.Kind(), nilWrapped.Visibility())
	}

	var nilErr *errors.Error
	if env := nilErr.Envelope(); !reflect.DeepEqual(env, errors.ErrorEnvelope{}) {
		t.Errorf("nil *Error.Envelope = %#v, want zero envelope", env)
	}

	plain := stdErrors.New("socket timeout")
	env := errors.EnvelopeOf(plain)
	if env.Code != errors.CodeInternal || env.Kind != errors.KindInternal {
		t.Errorf("plain envelope code/kind = %q/%q", env.Code, env.Kind)
	}

	if env.Message != errors.DefaultInternalMessage {
		t.Errorf("plain envelope message = %q, want generic internal", env.Message)
	}

	if env.Retryable {
		t.Error("plain envelope retryable = true")
	}
}
