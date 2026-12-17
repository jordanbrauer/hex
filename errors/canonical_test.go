package errors_test

import (
	stdErrors "errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jordanbrauer/hex/errors"
)

var (
	ErrOutOfStock = errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")
	ErrInvalidQty = errors.Invalid("widget.invalid_quantity", "quantity must be at least 1")
)

func TestKindHelpers_defineErrorsWithKindsAndDefaults(t *testing.T) {
	tests := []struct {
		name       string
		err        *errors.Error
		wantKind   errors.Kind
		wantCode   errors.Code
		retryable  bool
		visibility errors.Visibility
	}{
		{"invalid", errors.Invalid("app.invalid", "bad input"), errors.KindInvalidArgument, "app.invalid", false, errors.VisibilityPublic},
		{"unauthorized", errors.Unauthorized("app.unauthorized", "login required"), errors.KindUnauthorized, "app.unauthorized", false, errors.VisibilityPublic},
		{"forbidden", errors.Forbidden("app.forbidden", "denied"), errors.KindForbidden, "app.forbidden", false, errors.VisibilityPublic},
		{"not found", errors.NotFound("app.not_found", "missing"), errors.KindNotFound, "app.not_found", false, errors.VisibilityPublic},
		{"conflict", errors.Conflict("app.conflict", "already exists"), errors.KindConflict, "app.conflict", false, errors.VisibilityPublic},
		{"rate limited", errors.RateLimited("app.rate_limited", "slow down"), errors.KindRateLimited, "app.rate_limited", true, errors.VisibilityPublic},
		{"timeout", errors.Timeout("app.timeout", "timed out"), errors.KindTimeout, "app.timeout", true, errors.VisibilityPublic},
		{"unavailable", errors.Unavailable("app.unavailable", "offline"), errors.KindUnavailable, "app.unavailable", true, errors.VisibilityPublic},
		{"internal", errors.Internal("app.internal", "secret detail"), errors.KindInternal, "app.internal", false, errors.VisibilityInternal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var _ error = tt.err

			if got := tt.err.Code(); got != tt.wantCode {
				t.Errorf("Code = %q, want %q", got, tt.wantCode)
			}

			if got := tt.err.Kind(); got != tt.wantKind {
				t.Errorf("Kind = %q, want %q", got, tt.wantKind)
			}

			if got := tt.err.Visibility(); got != tt.visibility {
				t.Errorf("Visibility = %q, want %q", got, tt.visibility)
			}

			if got := tt.err.IsRetryable(); got != tt.retryable {
				t.Errorf("IsRetryable = %v, want %v", got, tt.retryable)
			}

			if got := errors.RetryableOf(tt.err); got != tt.retryable {
				t.Errorf("RetryableOf = %v, want %v", got, tt.retryable)
			}

			if got := errors.KindOf(tt.err); got != tt.wantKind {
				t.Errorf("KindOf = %q, want %q", got, tt.wantKind)
			}
		})
	}
}

func TestWith_returnsNewInstanceAndRendersTemplate(t *testing.T) {
	instance := ErrOutOfStock.With("sku", "A-1", "requested", 3, "available", 1)

	if instance == ErrOutOfStock {
		t.Fatal("With returned the sentinel pointer, want a new instance")
	}

	if got := ErrOutOfStock.Error(); got != "insufficient stock for {sku}" {
		t.Errorf("sentinel Error = %q, want untouched template rendering", got)
	}

	if attrs := ErrOutOfStock.Attrs(); attrs != nil {
		t.Errorf("sentinel Attrs = %#v, want nil", attrs)
	}

	if got := instance.Error(); got != "insufficient stock for A-1" {
		t.Errorf("instance Error = %q, want rendered template", got)
	}

	attrs := instance.Attrs()
	if attrs["sku"] != "A-1" {
		t.Errorf("Attrs[sku] = %#v, want A-1", attrs["sku"])
	}

	if requested, ok := attrs["requested"].(int); !ok || requested != 3 {
		t.Errorf("Attrs[requested] = %#v (%T), want typed int 3", attrs["requested"], attrs["requested"])
	}

	if got := errors.AttrsOf(instance)["available"]; got != 1 {
		t.Errorf("AttrsOf available = %#v, want 1", got)
	}
}

func TestWith_missingAndMalformedPlaceholdersArePreserved(t *testing.T) {
	err := ErrOutOfStock.With("requested", 3)
	if got := err.Error(); got != "insufficient stock for {sku}" {
		t.Errorf("Error = %q, want missing placeholder preserved", got)
	}

	weird := errors.Conflict("app.weird", "literal {not valid} and {ok} and trailing {")
	got := weird.Error()
	want := "literal {not valid} and {ok} and trailing {"

	if got != want {
		t.Errorf("Error = %q, want %q", got, want)
	}

	rendered := weird.With("ok", "value").Error()
	wantRendered := "literal {not valid} and value and trailing {"

	if rendered != wantRendered {
		t.Errorf("Error = %q, want %q", rendered, wantRendered)
	}
}

func TestWith_slogStyleBadKeys(t *testing.T) {
	err := errors.Conflict("app.badkeys", "message").
		With("ok", 1, "dangling").
		With(42, "ignored")

	attrs := err.Attrs()
	if attrs["ok"] != 1 {
		t.Errorf("Attrs[ok] = %#v, want 1", attrs["ok"])
	}

	if _, ok := attrs["!BADKEY"]; !ok {
		t.Errorf("Attrs = %#v, want !BADKEY entry for malformed args", attrs)
	}
}

func TestWithAndWrap_neverMutateSentinelAcrossConcurrentUse(t *testing.T) {
	const (
		goroutines = 32
		iterations = 50
	)

	var wg sync.WaitGroup

	errs := make(chan error, goroutines)

	for g := 0; g < goroutines; g++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				sku := fmt.Sprintf("SKU-%d-%d", id, i)
				cause := fmt.Errorf("cause %d", i)
				instance := ErrOutOfStock.
					With("sku", sku, "requested", i).
					Wrap(cause)

				if instance.Error() != "insufficient stock for "+sku+": cause "+fmt.Sprint(i) {
					errs <- fmt.Errorf("id %d iteration %d: Error = %q", id, i, instance.Error())
					return
				}

				if !errors.Is(instance, ErrOutOfStock) {
					errs <- fmt.Errorf("id %d iteration %d: Is(instance, sentinel) = false", id, i)
					return
				}

				if instance.Attrs()["sku"] != sku {
					errs <- fmt.Errorf("id %d iteration %d: Attrs = %#v", id, i, instance.Attrs())
					return
				}

				if ErrOutOfStock.Attrs() != nil || ErrOutOfStock.Unwrap() != nil {
					errs <- fmt.Errorf("sentinel was mutated: attrs=%#v cause=%v", ErrOutOfStock.Attrs(), ErrOutOfStock.Unwrap())
					return
				}
			}
		}(g)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}

	if got := ErrOutOfStock.Error(); got != "insufficient stock for {sku}" {
		t.Errorf("sentinel Error after concurrent use = %q", got)
	}
}

func TestWith_detailsAndFieldsAreDefensivelyCopied(t *testing.T) {
	path := []string{"items", "sku"}
	input := map[string]any{"nested": map[string]any{"count": 1}}
	fields := []errors.FieldError{{
		Field:   "sku",
		Path:    path,
		Code:    "required",
		Message: "sku is required",
	}}

	err := errors.Invalid("widget.invalid", "invalid widget").
		WithFields(fields...).
		WithDetails(input)

	path[0] = "mutated"
	fields[0].Field = "mutated"
	input["nested"].(map[string]any)["count"] = 99

	if got := err.Fields()[0].Field; got != "sku" {
		t.Errorf("Field = %q, want sku", got)
	}

	if got := err.Fields()[0].Path[0]; got != "items" {
		t.Errorf("Path[0] = %q, want items", got)
	}

	if got := err.Details()["nested"].(map[string]any)["count"]; got != 1 {
		t.Errorf("Details nested count = %v, want 1", got)
	}

	returnedFields := err.Fields()
	returnedFields[0].Path[0] = "changed"
	returnedDetails := err.Details()
	returnedDetails["nested"].(map[string]any)["count"] = 42

	if got := err.Fields()[0].Path[0]; got != "items" {
		t.Errorf("Fields exposed internal path: %q", got)
	}

	if got := err.Details()["nested"].(map[string]any)["count"]; got != 1 {
		t.Errorf("Details exposed internal map: %v", got)
	}

	if extracted := errors.FieldsOf(err); len(extracted) != 1 || extracted[0].Code != "required" {
		t.Errorf("FieldsOf = %#v, want one required field", extracted)
	}

	if details := errors.DetailsOf(err); details["nested"].(map[string]any)["count"] != 1 {
		t.Errorf("DetailsOf = %#v", details)
	}
}

func TestIsAsUnwrap_matchCodeAndPreserveCauseChain(t *testing.T) {
	cause := &customCause{message: "underlying"}

	instance := ErrOutOfStock.With("sku", "A-1", "requested", 99).Wrap(cause)

	if !errors.Is(instance, ErrOutOfStock) {
		t.Error("Is(instance, ErrOutOfStock) = false, want true")
	}

	if !stdErrors.Is(instance, cause) {
		t.Error("stdlib Is(instance, cause) = false, want true")
	}

	if got := errors.Unwrap(instance); got != cause {
		t.Errorf("Unwrap = %v, want cause", got)
	}

	var extracted *customCause
	if !errors.As(instance, &extracted) || extracted != cause {
		t.Errorf("As(customCause) = %v, want cause", extracted)
	}

	redefined := errors.Conflict("widget.out_of_stock", "different wording")
	if !errors.Is(redefined, ErrOutOfStock) {
		t.Error("Is(redefined same code, sentinel) = false, want true")
	}

	if errors.Is(ErrInvalidQty, ErrOutOfStock) {
		t.Error("Is(different code, sentinel) = true, want false")
	}

	if errors.Is(ErrOutOfStock, stdErrors.New("plain")) {
		t.Error("Is(sentinel, plain error) = true, want false")
	}

	wrapped := fmt.Errorf("request failed: %w", instance)
	if !errors.Is(wrapped, ErrOutOfStock) {
		t.Error("Is(fmt-wrapped instance, sentinel) = false, want true")
	}

	if errors.CodeOf(wrapped) != "widget.out_of_stock" {
		t.Errorf("CodeOf(wrapped) = %q", errors.CodeOf(wrapped))
	}
}

type customCause struct {
	message string
}

func (c *customCause) Error() string { return c.message }

func TestVisibilityAndRetryability_overrideDefaults(t *testing.T) {
	internal := errors.Internal("db.down", "database password is hunter2").
		With("dsn", "postgres://secret").
		WithDetail("host", "db.internal").
		WithFields(errors.FieldError{Field: "dsn", Code: "invalid", Message: "secret field"})

	if internal.Visibility() != errors.VisibilityInternal {
		t.Errorf("internal Visibility = %q, want internal", internal.Visibility())
	}

	if got := internal.Error(); got != "database password is hunter2" {
		t.Errorf("local Error = %q, want full local rendering", got)
	}

	env := internal.Envelope()
	if env.Message != errors.DefaultInternalMessage {
		t.Errorf("Envelope message = %q, want generic internal message", env.Message)
	}

	if len(env.Attrs) != 0 || len(env.Details) != 0 || len(env.Fields) != 0 {
		t.Errorf("internal Envelope leaked metadata: %#v", env)
	}

	public := internal.Public().WithDetail("safe", true)
	if public.Visibility() != errors.VisibilityPublic {
		t.Errorf("Public Visibility = %q, want public", public.Visibility())
	}

	if env := public.Envelope(); env.Message != "database password is hunter2" || env.Details["safe"] != true {
		t.Errorf("public Envelope = %#v", env)
	}

	rate := errors.RateLimited("api.rate_limited", "slow down").Retryable(false)
	if rate.IsRetryable() {
		t.Error("explicit Retryable(false) was not honored")
	}

	if !errors.RateLimited("api.rate_limited", "slow down").IsRetryable() {
		t.Error("rate-limited default retryable = false, want true")
	}
}

func TestAdvancedMetadata_doesNotMutateBaseDefinition(t *testing.T) {
	base := errors.RateLimited("api.rate_limited", "slow down")
	advanced := base.
		Retryable(false).
		MessageKey("errors.rate_limited").
		Doc("Raised when the caller exceeds its rate budget")

	if !base.IsRetryable() {
		t.Error("base definition mutated by Retryable builder")
	}

	if errors.MessageKeyOf(base) != "" || errors.DocOf(base) != "" {
		t.Error("base definition mutated by metadata builders")
	}

	if advanced.IsRetryable() {
		t.Error("advanced IsRetryable = true, want false")
	}

	if got := errors.MessageKeyOf(advanced); got != "errors.rate_limited" {
		t.Errorf("MessageKeyOf = %q", got)
	}

	if got := errors.DocOf(advanced); got != "Raised when the caller exceeds its rate budget" {
		t.Errorf("DocOf = %q", got)
	}
}

func TestNormalize_plainErrorsBecomeInternalWithoutLosingCause(t *testing.T) {
	plain := stdErrors.New("database password is hunter2")
	normalized := errors.Normalize(plain)

	if normalized == nil {
		t.Fatal("Normalize(plain) = nil")
	}

	if normalized.Code() != errors.CodeInternal || normalized.Kind() != errors.KindInternal {
		t.Errorf("normalized = code %q kind %q, want internal/internal", normalized.Code(), normalized.Kind())
	}

	if got := normalized.Error(); got != "database password is hunter2" {
		t.Errorf("Error = %q, want original message rendered once", got)
	}

	if !errors.Is(normalized, plain) {
		t.Error("normalized lost cause: Is(normalized, plain) = false")
	}

	if got := errors.Unwrap(normalized); got != plain {
		t.Errorf("Unwrap = %v, want plain", got)
	}

	env := errors.EnvelopeOf(plain)
	if env.Code != errors.CodeInternal || env.Kind != errors.KindInternal {
		t.Errorf("plain envelope = code %q kind %q", env.Code, env.Kind)
	}

	if env.Message != errors.DefaultInternalMessage {
		t.Errorf("plain envelope message = %q, want generic internal", env.Message)
	}

	if errors.CodeOf(plain) != errors.CodeInternal || errors.KindOf(plain) != errors.KindInternal {
		t.Errorf("plain CodeOf/KindOf = %q/%q", errors.CodeOf(plain), errors.KindOf(plain))
	}

	if errors.VisibilityOf(plain) != errors.VisibilityInternal {
		t.Errorf("plain VisibilityOf = %q, want internal", errors.VisibilityOf(plain))
	}

	if errors.RetryableOf(plain) || errors.HTTPStatus(plain) != 500 {
		t.Errorf("plain retryable=%v status=%d", errors.RetryableOf(plain), errors.HTTPStatus(plain))
	}

	if errors.Normalize(nil) != nil {
		t.Error("Normalize(nil) != nil")
	}

	canonical := errors.NotFound("widget.missing", "missing")
	if errors.Normalize(canonical) != canonical {
		t.Error("Normalize(canonical) returned a different instance")
	}
}

type customCodedError struct {
	code   errors.Code
	fields []errors.FieldError
	cause  error
}

func (e *customCodedError) Error() string { return "custom coded failure" }

func (e *customCodedError) Code() errors.Code { return e.code }

func (e *customCodedError) Fields() []errors.FieldError { return e.fields }

func (e *customCodedError) Unwrap() error { return e.cause }

func TestCustomCodedAndFieldedErrors_areRecognizedWithoutEmbedding(t *testing.T) {
	custom := &customCodedError{
		code:   errors.CodeNotFound,
		fields: []errors.FieldError{{Field: "id", Code: "missing", Message: "id not found"}},
		cause:  stdErrors.New("row missing"),
	}

	if got := errors.CodeOf(custom); got != errors.CodeNotFound {
		t.Errorf("CodeOf(custom) = %q, want CodeNotFound", got)
	}

	if got := errors.KindOf(custom); got != errors.KindNotFound {
		t.Errorf("KindOf(custom) = %q, want KindNotFound", got)
	}

	fields := errors.FieldsOf(custom)
	if len(fields) != 1 || fields[0].Field != "id" {
		t.Errorf("FieldsOf(custom) = %#v", fields)
	}

	wrapped := fmt.Errorf("outer: %w", custom)
	if errors.CodeOf(wrapped) != errors.CodeNotFound {
		t.Errorf("CodeOf(wrapped custom) = %q", errors.CodeOf(wrapped))
	}

	if len(errors.FieldsOf(wrapped)) != 1 {
		t.Errorf("FieldsOf(wrapped custom) = %#v", errors.FieldsOf(wrapped))
	}

	var fielded errors.Fielded
	if !errors.As(wrapped, &fielded) {
		t.Error("errors.As(wrapped, &Fielded) = false")
	}

	env := errors.EnvelopeOf(custom)
	if env.Code != errors.CodeNotFound || env.Kind != errors.KindNotFound {
		t.Errorf("custom envelope = code %q kind %q", env.Code, env.Kind)
	}

	if env.Message != "custom coded failure" {
		t.Errorf("custom envelope message = %q", env.Message)
	}

	if len(env.Fields) != 1 || env.Fields[0].Field != "id" {
		t.Errorf("custom envelope fields = %#v", env.Fields)
	}

	if env.Retryable {
		t.Error("custom not_found envelope retryable = true")
	}

	wrappedEnv := errors.EnvelopeOf(wrapped)
	if wrappedEnv.Code != errors.CodeNotFound || wrappedEnv.Kind != errors.KindNotFound {
		t.Errorf("wrapped custom envelope = code %q kind %q", wrappedEnv.Code, wrappedEnv.Kind)
	}
}

type curatedCustomError struct {
	message string
}

func (e *curatedCustomError) Error() string         { return "secret detail hunter2" }
func (e *curatedCustomError) Code() errors.Code     { return "widget.secret" }
func (e *curatedCustomError) Kind() errors.Kind     { return errors.KindRateLimited }
func (e *curatedCustomError) PublicMessage() string { return e.message }
func (e *curatedCustomError) IsRetryable() bool     { return false }

func TestNormalize_customPreservesProjectionMetadata(t *testing.T) {
	custom := &curatedCustomError{message: "slow down"}

	if got := errors.EnvelopeOf(custom).Message; got != "slow down" {
		t.Fatalf("direct custom envelope message = %q", got)
	}

	normalized := errors.Normalize(custom)
	if normalized.Code() != "widget.secret" || normalized.Kind() != errors.KindRateLimited {
		t.Errorf("normalized code/kind = %q/%q", normalized.Code(), normalized.Kind())
	}

	if got := normalized.Error(); got != "secret detail hunter2" {
		t.Errorf("normalized local Error = %q, want original full rendering", got)
	}

	if got := normalized.PublicMessage(); got != "slow down" {
		t.Errorf("normalized PublicMessage = %q, want curated public message", got)
	}

	if errors.RetryableOf(normalized) {
		t.Error("normalized retryable = true, want preserved explicit false")
	}

	if got := errors.EnvelopeOf(normalized); got.Message != "slow down" || got.Retryable {
		t.Errorf("normalized envelope = %#v", got)
	}
}

type customKindedError struct {
	base *errors.Error
}

func (e *customKindedError) Error() string               { return e.base.Error() }
func (e *customKindedError) Code() errors.Code           { return e.base.Code() }
func (e *customKindedError) Kind() errors.Kind           { return e.base.Kind() }
func (e *customKindedError) Fields() []errors.FieldError { return e.base.Fields() }
func (e *customKindedError) Unwrap() error               { return e.base }

func TestCustomError_withNamedCanonicalBaseKeepsProjection(t *testing.T) {
	custom := &customKindedError{
		base: errors.RateLimited("api.rate_limited", "slow down for {client}").
			With("client", "acme").
			WithDetail("retry_after_seconds", 30),
	}

	if errors.CodeOf(custom) != "api.rate_limited" {
		t.Errorf("CodeOf(custom) = %q", errors.CodeOf(custom))
	}

	if errors.KindOf(custom) != errors.KindRateLimited {
		t.Errorf("KindOf(custom) = %q", errors.KindOf(custom))
	}

	if !errors.RetryableOf(custom) {
		t.Error("RetryableOf(custom) = false, want kind default true")
	}

	env := errors.EnvelopeOf(custom)
	if env.Code != "api.rate_limited" || env.Kind != errors.KindRateLimited {
		t.Errorf("custom envelope = %#v", env)
	}

	if env.Message != "slow down for acme" || env.Details["retry_after_seconds"] != 30 {
		t.Errorf("custom envelope projection = %#v", env)
	}
}

func TestCatalog_isOptionalAndImmutable(t *testing.T) {
	definitions := []*errors.Error{
		ErrOutOfStock,
		nil,
		ErrInvalidQty,
		errors.Conflict("widget.out_of_stock", "duplicate code should lose"),
	}

	catalog := errors.NewCatalog(definitions...)
	if catalog.Len() != 2 {
		t.Fatalf("Len = %d, want 2", catalog.Len())
	}

	got, ok := catalog.Lookup("widget.out_of_stock")
	if !ok || got != ErrOutOfStock {
		t.Errorf("Lookup(out_of_stock) = %v, %v; want sentinel", got, ok)
	}

	if _, ok := catalog.Lookup("missing"); ok {
		t.Error("Lookup(missing) = true, want false")
	}

	returned := catalog.Definitions()
	returned[0] = nil
	if catalog.Definitions()[0] != ErrOutOfStock {
		t.Error("Definitions returned mutable internal slice")
	}

	var nilCatalog *errors.Catalog
	if nilCatalog.Len() != 0 {
		t.Error("nil catalog Len != 0")
	}
}

func TestDetails_areDistinctFromAttrsAndCause(t *testing.T) {
	cause := stdErrors.New("socket timeout")

	err := errors.Timeout("api.timeout", "upstream took too long").
		With("endpoint", "/widgets").
		WithDetail("timeout_ms", 250).
		Wrap(cause)

	if !reflect.DeepEqual(err.Attrs(), map[string]any{"endpoint": "/widgets"}) {
		t.Errorf("Attrs = %#v", err.Attrs())
	}

	if !reflect.DeepEqual(err.Details(), map[string]any{"timeout_ms": 250}) {
		t.Errorf("Details = %#v", err.Details())
	}

	if !errors.Is(err, cause) {
		t.Error("cause lost")
	}

	if got := err.Attrs()["endpoint"]; got != "/widgets" {
		t.Errorf("endpoint = %#v", got)
	}

	durationErr := errors.Conflict("app.copied", "copied").
		With("took", 1500*time.Millisecond)

	if got := durationErr.Attrs()["took"]; got != 1500*time.Millisecond {
		t.Errorf("typed duration attr = %#v, want duration preserved", got)
	}
}
