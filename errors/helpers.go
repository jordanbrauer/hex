package errors

import (
	stdErrors "errors"
	"net/http"
)

// Coded is implemented by errors that expose a stable hex/errors code without
// embedding *Error. CodeOf recognizes it anywhere in a wrapped error chain.
type Coded interface {
	Code() Code
}

// Fielded is implemented by errors that expose structured validation field
// failures without embedding *Error. FieldsOf recognizes it anywhere in a
// wrapped error chain.
type Fielded interface {
	Fields() []FieldError
}

// Kinded is implemented by errors that expose a canonical Kind without
// embedding *Error. KindOf recognizes it anywhere in a wrapped error chain.
type Kinded interface {
	Kind() Kind
}

// CodeOf returns err's code if it (or any wrapped error) implements Coded;
// plain errors normalize to CodeInternal, and nil returns the empty code.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}

	var coded Coded
	if stdErrors.As(err, &coded) {
		if code := coded.Code(); code != "" {
			return code
		}
	}

	return CodeInternal
}

// KindOf returns err's bounded kind if it (or any wrapped error) implements
// Kinded, deriving it from the code for legacy errors and normalizing plain
// Go errors to KindInternal. Nil returns the empty kind.
func KindOf(err error) Kind {
	if err == nil {
		return ""
	}

	var kinded Kinded
	if stdErrors.As(err, &kinded) {
		if kind := kinded.Kind(); kind != "" {
			return kind
		}
	}

	var coded Coded
	if stdErrors.As(err, &coded) {
		return kindForCode(coded.Code())
	}

	return KindInternal
}

// FieldsOf returns a defensive copy of err's structured field errors when any
// error in the chain implements Fielded, otherwise nil.
func FieldsOf(err error) []FieldError {
	if err == nil {
		return nil
	}

	var fielded Fielded
	if stdErrors.As(err, &fielded) {
		return cloneFieldErrors(fielded.Fields())
	}

	return nil
}

// AttrsOf returns a copy of err's public attributes when the error exposes
// them, otherwise nil. Internal-only attributes are never returned.
func AttrsOf(err error) map[string]any {
	if err == nil {
		return nil
	}

	var carrier interface {
		Attrs() map[string]any
	}

	if stdErrors.As(err, &carrier) {
		return cloneStringMap(carrier.Attrs())
	}

	return nil
}

// DetailsOf returns a copy of err's public details when the error exposes
// them, otherwise nil.
func DetailsOf(err error) map[string]any {
	if err == nil {
		return nil
	}

	var carrier interface {
		Details() map[string]any
	}

	if stdErrors.As(err, &carrier) {
		return cloneStringMap(carrier.Details())
	}

	return nil
}

// VisibilityOf returns err's effective visibility. Internal-kind errors and
// plain Go errors are internal; other recognized errors default to public.
func VisibilityOf(err error) Visibility {
	if err == nil {
		return ""
	}

	var carrier interface {
		Visibility() Visibility
	}

	if stdErrors.As(err, &carrier) {
		if visibility := carrier.Visibility(); visibility != "" {
			return visibility
		}
	}

	return defaultVisibility(KindOf(err))
}

// RetryableOf returns err's effective retryability hint, honoring explicit
// Retryable metadata and otherwise deriving the default from the kind.
func RetryableOf(err error) bool {
	if err == nil {
		return false
	}

	var carrier interface {
		IsRetryable() bool
	}

	if stdErrors.As(err, &carrier) {
		return carrier.IsRetryable()
	}

	return defaultRetryable(KindOf(err))
}

// MessageKeyOf returns err's optional message/localization key, or "".
func MessageKeyOf(err error) string {
	if err == nil {
		return ""
	}

	var carrier interface {
		MessageKeyValue() string
	}

	if stdErrors.As(err, &carrier) {
		return carrier.MessageKeyValue()
	}

	return ""
}

// DocOf returns err's optional documentation string, or "".
func DocOf(err error) string {
	if err == nil {
		return ""
	}

	var carrier interface {
		DocValue() string
	}

	if stdErrors.As(err, &carrier) {
		return carrier.DocValue()
	}

	return ""
}

// Normalize converts any error into a canonical *Error. Canonical errors are
// returned unchanged; custom Coded/Fielded errors keep their metadata with a
// local cause; plain Go errors become internal errors that preserve the
// original error for errors.Is/As/Unwrap.
func Normalize(err error) *Error {
	if err == nil {
		return nil
	}

	var canonical *Error
	if stdErrors.As(err, &canonical) {
		return canonical
	}

	code := CodeOf(err)
	if code == "" {
		code = CodeInternal
	}

	kind := KindOf(err)
	normalized := &Error{
		code:        code,
		kind:        kind,
		template:    err.Error(),
		attrs:       AttrsOf(err),
		fields:      FieldsOf(err),
		details:     DetailsOf(err),
		cause:       err,
		causeIsSelf: true,
		visibility:  VisibilityOf(err),
	}

	if normalized.visibility == "" {
		normalized.visibility = defaultVisibility(kind)
	}

	var publicMessager interface {
		PublicMessage() string
	}
	if stdErrors.As(err, &publicMessager) {
		normalized.publicMessage = publicMessager.PublicMessage()
		normalized.hasPublicMessage = true
	}

	var retryableCarrier interface {
		IsRetryable() bool
	}
	if stdErrors.As(err, &retryableCarrier) {
		normalized.retryable = retryableCarrier.IsRetryable()
		normalized.retryableSet = true
	}

	return normalized
}

// HTTPStatus maps err's kind (or legacy code) to a sensible default HTTP
// status for compatibility. Unknown errors and plain Go errors map to 500.
// Transport providers should own app-specific mappings instead of extending
// this helper.
func HTTPStatus(err error) int {
	switch KindOf(err) {
	case KindInvalidArgument:
		return http.StatusBadRequest
	case KindUnauthorized:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindRateLimited:
		return http.StatusTooManyRequests
	case KindTimeout:
		return http.StatusGatewayTimeout
	case KindUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// Is is a passthrough to errors.Is for consumers who use this package by
// default and want to avoid two errors imports.
func Is(err, target error) bool { return stdErrors.Is(err, target) }

// As is a passthrough to errors.As.
func As(err error, target any) bool { return stdErrors.As(err, target) }

// Unwrap is a passthrough to errors.Unwrap.
func Unwrap(err error) error { return stdErrors.Unwrap(err) }

// Join is a passthrough to errors.Join.
func Join(errs ...error) error { return stdErrors.Join(errs...) }
