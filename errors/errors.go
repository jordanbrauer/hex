// Package errors is hex's canonical error vocabulary. It adds a stable,
// machine-readable Code, a bounded Kind taxonomy, named-attribute message
// templates, typed slog-style attributes, structured validation Fields, safe
// Details, visibility and retryability metadata, and a local Cause chain on
// top of the standard library's errors package.
//
// The simple path is one-line immutable sentinels:
//
//	var ErrOutOfStock = errors.Conflict(
//		"widget.out_of_stock",
//		"insufficient stock for {sku}",
//	)
//
// Send a new instance without mutating the sentinel:
//
//	return ErrOutOfStock.
//		With("sku", id, "requested", qty, "available", available).
//		Wrap(cause)
//
// Error instances render prose for Go ergonomics through Error(), while
// ErrorEnvelope projects only the stable, wire-safe subset (code, kind,
// rendered message, fields, public attributes/details, retryability) with
// EnvelopeOf. Go error causes stay local for errors.Is/As/Unwrap and are never
// serialized.
//
// Plain fmt.Errorf and standard-library errors remain valid: hex normalizes
// them to the internal kind/code for boundaries and metadata helpers. This
// package does not own transport mapping; HTTPStatus remains a compatibility
// helper for default kind-to-status hints.
package errors

import (
	stdErrors "errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"
)

// Code is a stable machine-readable identifier. Applications are encouraged
// to namespace their own codes, for example "widget.out_of_stock".
type Code string

// Common code constants. Consumers may extend with their own; these cover
// the most frequent failures and match the kind names.
const (
	CodeInternal        Code = "internal"
	CodeInvalidArgument Code = "invalid_argument"
	CodeNotFound        Code = "not_found"
	CodeConflict        Code = "conflict"
	CodeUnauthorized    Code = "unauthorized"
	CodeForbidden       Code = "forbidden"
	CodeRateLimited     Code = "rate_limited"
	CodeUnavailable     Code = "unavailable"
	CodeTimeout         Code = "timeout"
)

// Kind is the bounded error taxonomy used for default mapping, policy, and
// retryability hints. Kinds are snake_case so they can also be surfaced on
// the wire and in telemetry labels without translation.
type Kind string

// Canonical error kinds. KindInvalidArgument covers both schema validation
// failures and malformed input; fields carry the per-input detail.
const (
	KindInvalidArgument Kind = "invalid_argument"
	KindUnauthorized    Kind = "unauthorized"
	KindForbidden       Kind = "forbidden"
	KindNotFound        Kind = "not_found"
	KindConflict        Kind = "conflict"
	KindRateLimited     Kind = "rate_limited"
	KindTimeout         Kind = "timeout"
	KindUnavailable     Kind = "unavailable"
	KindInternal        Kind = "internal"
)

// Visibility controls whether an error's message, attributes, and details may
// be projected to a public payload such as an ErrorEnvelope.
type Visibility string

const (
	// VisibilityPublic allows the rendered message, public attributes, and
	// public details through an ErrorEnvelope.
	VisibilityPublic Visibility = "public"
	// VisibilityInternal projects only DefaultInternalMessage and suppresses
	// attributes and details; the full rendering remains available locally.
	VisibilityInternal Visibility = "internal"
)

// DefaultInternalMessage is the generic public message used for internal-only
// errors and normalized plain Go errors.
const DefaultInternalMessage = "internal error"

// FieldError is one structured validation failure shared by hex/errors,
// hex/validate, hex/model, and transport projections. Its JSON shape is
// deliberately transport-neutral and safe to expose.
type FieldError struct {
	// Field is the canonical model field name or snake_case input field name.
	Field string `json:"field"`
	// Path is the full validation path, with the leaf field last.
	Path []string `json:"path,omitempty"`
	// Code is the validation rule or issue code, for example "required" or "min".
	Code string `json:"code,omitempty"`
	// Message is a human-readable validation message safe to expose.
	Message string `json:"message"`
}

// Error is the canonical structured error type. Instances are immutable after
// construction: With, Wrap, and the other builder methods return fresh values
// so package-level sentinels are safe for concurrent reuse.
type Error struct {
	code             Code
	kind             Kind
	template         string
	attrs            map[string]any
	internalAttrs    map[string]any
	fields           []FieldError
	details          map[string]any
	cause            error
	causeIsSelf      bool
	publicMessage    string
	hasPublicMessage bool
	visibility       Visibility
	retryable        bool
	retryableSet     bool
	messageKey       string
	doc              string
}

// Invalid returns a new immutable error with KindInvalidArgument. The message
// may be static or contain {name} placeholders filled from With attributes.
func Invalid(code Code, message string) *Error {
	return newError(KindInvalidArgument, code, message)
}

// Unauthorized returns a new immutable error with KindUnauthorized.
func Unauthorized(code Code, message string) *Error {
	return newError(KindUnauthorized, code, message)
}

// Forbidden returns a new immutable error with KindForbidden.
func Forbidden(code Code, message string) *Error {
	return newError(KindForbidden, code, message)
}

// NotFound returns a new immutable error with KindNotFound.
func NotFound(code Code, message string) *Error {
	return newError(KindNotFound, code, message)
}

// Conflict returns a new immutable error with KindConflict.
func Conflict(code Code, message string) *Error {
	return newError(KindConflict, code, message)
}

// RateLimited returns a new immutable error with KindRateLimited.
func RateLimited(code Code, message string) *Error {
	return newError(KindRateLimited, code, message)
}

// Timeout returns a new immutable error with KindTimeout.
func Timeout(code Code, message string) *Error {
	return newError(KindTimeout, code, message)
}

// Unavailable returns a new immutable error with KindUnavailable.
func Unavailable(code Code, message string) *Error {
	return newError(KindUnavailable, code, message)
}

// Internal returns a new immutable error with KindInternal. Internal errors
// default to VisibilityInternal, so their public envelope uses the generic
// DefaultInternalMessage; call Public to expose a curated message explicitly.
func Internal(code Code, message string) *Error {
	return newError(KindInternal, code, message)
}

func newError(kind Kind, code Code, message string) *Error {
	return &Error{
		code:       code,
		kind:       kind,
		template:   message,
		visibility: defaultVisibility(kind),
	}
}

// New returns a fresh Error with the given code and message. Its kind is
// derived from the common code constants when possible, otherwise internal.
// New preserves compatibility with earlier hex/errors releases; prefer the
// kind helpers for new definitions.
func New(code Code, msg string) *Error {
	kind := kindForCode(code)
	return newError(kind, code, msg)
}

// Newf is New with fmt.Sprintf-style formatting. The formatted result is
// stored as the rendered template; no attributes are attached.
func Newf(code Code, format string, args ...any) *Error {
	kind := kindForCode(code)
	return newError(kind, code, fmt.Sprintf(format, args...))
}

// Wrap attaches cause to a new Error carrying the formatted message. The
// result satisfies errors.Is/errors.As against both the target sentinel and
// the cause. If target is nil, the cause's own code, kind, and visibility are
// preserved when possible.
func Wrap(cause error, target *Error, format string, args ...any) *Error {
	message := fmt.Sprintf(format, args...)

	if target != nil {
		e := target.clone()
		e.template = message
		e.cause = cause
		e.causeIsSelf = false
		e.publicMessage = ""
		e.hasPublicMessage = false

		return e
	}

	code := CodeOf(cause)
	kind := KindOf(cause)
	if kind == "" {
		kind = KindInternal
	}

	visibility := VisibilityOf(cause)
	if visibility == "" {
		visibility = defaultVisibility(kind)
	}

	e := newError(kind, code, message)
	e.visibility = visibility
	e.cause = cause

	return e
}

// Error returns the rendered message, followed by the cause when one is
// attached. Error is a human rendering only; framework code reads structured
// metadata instead of parsing it.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}

	message := e.render(e.publicAttrs(), e.internalAttrs)

	if e.cause == nil {
		return message
	}

	if message == "" {
		return e.cause.Error()
	}

	if e.causeIsSelf {
		return message
	}

	return message + ": " + e.cause.Error()
}

// Code returns the error's stable code, or CodeInternal when unset.
func (e *Error) Code() Code {
	if e == nil || e.code == "" {
		return CodeInternal
	}

	return e.code
}

// Kind returns the error's bounded kind, deriving it from the code when unset
// and falling back to KindInternal.
func (e *Error) Kind() Kind {
	if e == nil {
		return KindInternal
	}

	if e.kind != "" {
		return e.kind
	}

	return kindForCode(e.code)
}

// Template returns the unrendered static message or template.
func (e *Error) Template() string {
	if e == nil {
		return ""
	}

	return e.template
}

// Message returns the rendered template message without the cause chain.
func (e *Error) Message() string {
	if e == nil {
		return ""
	}

	return e.render(e.publicAttrs(), e.internalAttrs)
}

// PublicMessage returns the message safe for a public wire projection. Internal
// errors return DefaultInternalMessage; public errors render using public
// attributes only so internal-only attributes cannot leak through placeholders.
// When an error was built as a context wrapper with no template, the first
// public canonical message in its local cause chain is used.
func (e *Error) PublicMessage() string {
	if e == nil {
		return ""
	}

	if e.Visibility() == VisibilityInternal {
		return DefaultInternalMessage
	}

	if e.hasPublicMessage {
		return e.publicMessage
	}

	message := e.render(e.publicAttrs(), nil)
	if message != "" || e.cause == nil {
		return message
	}

	var carrier interface {
		PublicMessage() string
	}

	if stdErrors.As(e.cause, &carrier) {
		if causeMessage := carrier.PublicMessage(); causeMessage != "" {
			return causeMessage
		}
	}

	return message
}

// Unwrap returns the local wrapped cause so errors.Is and errors.As walk the
// chain.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.cause
}

// Is matches canonical errors by code/definition equality. This keeps sentinel
// comparisons working across wrapped and reconstructed errors:
//
//	errors.Is(err, ErrOutOfStock)
func (e *Error) Is(target error) bool {
	if e == nil || target == nil {
		return false
	}

	switch t := target.(type) {
	case *Error:
		return t != nil && e.Code() == t.Code()
	case Coded:
		return e.Code() == t.Code()
	default:
		return false
	}
}

// Visibility returns the error's effective visibility. Errors with an internal
// kind default to VisibilityInternal.
func (e *Error) Visibility() Visibility {
	if e == nil {
		return ""
	}

	if e.visibility != "" {
		return e.visibility
	}

	return defaultVisibility(e.Kind())
}

// IsRetryable returns the effective retryability hint. Explicit Retryable
// settings win; otherwise the hint derives from the kind.
func (e *Error) IsRetryable() bool {
	if e == nil {
		return false
	}

	if e.retryableSet {
		return e.retryable
	}

	return defaultRetryable(e.Kind())
}

// MessageKeyValue returns the optional localization/message key.
func (e *Error) MessageKeyValue() string {
	if e == nil {
		return ""
	}

	return e.messageKey
}

// DocValue returns the optional documentation string attached to the error.
func (e *Error) DocValue() string {
	if e == nil {
		return ""
	}

	return e.doc
}

// Attrs returns a copy of the public typed attributes attached with With.
func (e *Error) Attrs() map[string]any {
	if e == nil || len(e.attrs) == 0 {
		return nil
	}

	return cloneStringMap(e.attrs)
}

// InternalAttrs returns a copy of the internal-only attributes attached with
// WithInternal. They participate in local rendering and logs, never in an
// ErrorEnvelope.
func (e *Error) InternalAttrs() map[string]any {
	if e == nil || len(e.internalAttrs) == 0 {
		return nil
	}

	return cloneStringMap(e.internalAttrs)
}

// Fields returns a copy of the structured validation field errors, or nil when
// none are attached.
func (e *Error) Fields() []FieldError {
	if e == nil || len(e.fields) == 0 {
		return nil
	}

	return cloneFieldErrors(e.fields)
}

// Details returns a copy of the explicitly public, safe extension details.
func (e *Error) Details() map[string]any {
	if e == nil || len(e.details) == 0 {
		return nil
	}

	return cloneStringMap(e.details)
}

// With attaches slog-style key/value attribute pairs to a new copy of the
// error. Sentinel values are never mutated. A trailing key with no value, or
// a non-string key, becomes a "!BADKEY" attribute following slog conventions.
func (e *Error) With(args ...any) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	out.attrs = mergeArgs(out.attrs, args)

	return out
}

// WithInternal attaches internal-only slog-style attributes to a new copy of
// the error. Internal attributes render locally but are excluded from public
// envelopes even when the error is public.
func (e *Error) WithInternal(args ...any) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	out.internalAttrs = mergeArgs(out.internalAttrs, args)

	return out
}

// WithFields returns a new copy of the error with the given structured field
// errors appended. Field paths are defensively copied.
func (e *Error) WithFields(fields ...FieldError) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	if len(fields) > 0 {
		out.fields = append(out.fields, cloneFieldErrors(fields)...)
	}

	return out
}

// WithDetail returns a new copy of the error with one public detail merged in.
func (e *Error) WithDetail(key string, value any) *Error {
	if e == nil {
		return nil
	}

	return e.WithDetails(map[string]any{key: value})
}

// WithDetails returns a new copy of the error with the safe public details
// merged in. The input map and its nested maps/slices are defensively copied.
func (e *Error) WithDetails(details map[string]any) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	if len(details) > 0 {
		if out.details == nil {
			out.details = make(map[string]any, len(details))
		}

		for key, value := range details {
			out.details[key] = cloneAny(value)
		}
	}

	return out
}

// WithVisibility returns a new copy of the error with explicit visibility.
func (e *Error) WithVisibility(visibility Visibility) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	out.visibility = visibility

	return out
}

// Public returns a new copy of the error marked VisibilityPublic.
func (e *Error) Public() *Error {
	return e.WithVisibility(VisibilityPublic)
}

// Internal returns a new copy of the error marked VisibilityInternal.
func (e *Error) Internal() *Error {
	return e.WithVisibility(VisibilityInternal)
}

// Retryable returns a new copy of the error with an explicit retryability hint.
func (e *Error) Retryable(retryable bool) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	out.retryable = retryable
	out.retryableSet = true

	return out
}

// MessageKey returns a new copy of the error with an optional message or
// localization key.
func (e *Error) MessageKey(key string) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	out.messageKey = key

	return out
}

// Doc returns a new copy of the error with an optional documentation string.
func (e *Error) Doc(doc string) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	out.doc = doc

	return out
}

// Wrap returns a new copy of the error with cause attached as its local Go
// cause. The receiver, including any sentinel, is never mutated.
func (e *Error) Wrap(cause error) *Error {
	if e == nil {
		return nil
	}

	out := e.clone()
	out.cause = cause
	out.causeIsSelf = false

	return out
}

func (e *Error) clone() *Error {
	if e == nil {
		return nil
	}

	out := *e
	out.attrs = cloneStringMap(e.attrs)
	out.internalAttrs = cloneStringMap(e.internalAttrs)
	out.fields = cloneFieldErrors(e.fields)
	out.details = cloneStringMap(e.details)

	return &out
}

func (e *Error) publicAttrs() map[string]any {
	if e == nil {
		return nil
	}

	return e.attrs
}

func (e *Error) render(public, internal map[string]any) string {
	return renderTemplate(e.template, func(name string) (any, bool) {
		if value, ok := public[name]; ok {
			return value, true
		}

		if value, ok := internal[name]; ok {
			return value, true
		}

		return nil, false
	})
}

// renderTemplate substitutes {name} placeholders whose names map to present
// attributes. Unknown placeholders and malformed braces are preserved
// literally so missing attributes are deterministic and visible.
func renderTemplate(template string, lookup func(string) (any, bool)) string {
	if template == "" || !strings.ContainsRune(template, '{') {
		return template
	}

	var b strings.Builder
	b.Grow(len(template))

	for i := 0; i < len(template); {
		if template[i] != '{' {
			b.WriteByte(template[i])
			i++

			continue
		}

		end := strings.IndexByte(template[i+1:], '}')
		if end < 0 {
			b.WriteString(template[i:])

			break
		}

		end += i + 1
		name := template[i+1 : end]
		if !validPlaceholder(name) {
			b.WriteByte(template[i])
			i++

			continue
		}

		if value, ok := lookup(name); ok {
			b.WriteString(formatAttr(value))
			i = end + 1

			continue
		}

		b.WriteString(template[i : end+1])
		i = end + 1
	}

	return b.String()
}

func validPlaceholder(name string) bool {
	if name == "" {
		return false
	}

	for i := 0; i < len(name); i++ {
		c := name[i]
		if i == 0 {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '_' {
				return false
			}

			continue
		}

		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') &&
			(c < '0' || c > '9') && c != '_' && c != '.' && c != '-' {
			return false
		}
	}

	return true
}

func formatAttr(value any) string {
	if value == nil {
		return "<nil>"
	}

	return fmt.Sprint(value)
}

// mergeArgs merges slog-style alternating key/value arguments into target,
// returning a fresh map when target is nil.
func mergeArgs(target map[string]any, args []any) map[string]any {
	if len(args) == 0 {
		return cloneStringMap(target)
	}

	out := target
	if out == nil {
		out = make(map[string]any)
	} else {
		out = cloneStringMap(out)
	}

	for len(args) > 0 {
		if len(args) == 1 {
			out["!BADKEY"] = cloneAny(args[0])
			args = nil

			continue
		}

		key, ok := args[0].(string)
		if !ok {
			out["!BADKEY"] = cloneAny(args[0])
			args = args[1:]

			continue
		}

		out[key] = cloneAny(args[1])
		args = args[2:]
	}

	return out
}

// kindForCode maps legacy/common code constants onto the canonical kind
// taxonomy. Unknown application codes default to KindInternal unless a kind
// helper set the kind explicitly.
func kindForCode(code Code) Kind {
	switch code {
	case CodeInvalidArgument:
		return KindInvalidArgument
	case CodeUnauthorized:
		return KindUnauthorized
	case CodeForbidden:
		return KindForbidden
	case CodeNotFound:
		return KindNotFound
	case CodeConflict:
		return KindConflict
	case CodeRateLimited:
		return KindRateLimited
	case CodeTimeout:
		return KindTimeout
	case CodeUnavailable:
		return KindUnavailable
	default:
		return KindInternal
	}
}

func defaultVisibility(kind Kind) Visibility {
	if kind == KindInternal {
		return VisibilityInternal
	}

	return VisibilityPublic
}

func defaultRetryable(kind Kind) bool {
	switch kind {
	case KindRateLimited, KindTimeout, KindUnavailable:
		return true
	default:
		return false
	}
}

func cloneFieldErrors(fields []FieldError) []FieldError {
	if len(fields) == 0 {
		return nil
	}

	out := make([]FieldError, len(fields))

	for i, field := range fields {
		field.Path = append([]string(nil), field.Path...)
		out[i] = field
	}

	return out
}

func cloneStringMap(values map[string]any) map[string]any {
	if len(values) == 0 {
		return nil
	}

	out := make(map[string]any, len(values))

	for key, value := range values {
		out[key] = cloneAny(value)
	}

	return out
}

// cloneAny defensively copies mutable Go values (maps, slices, arrays) while
// preserving their concrete types and leaving immutable values untouched.
func cloneAny(value any) any {
	if value == nil {
		return nil
	}

	return cloneReflect(reflect.ValueOf(value)).Interface()
}

func cloneReflect(value reflect.Value) reflect.Value {
	if !value.IsValid() {
		return value
	}

	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}

		out := reflect.New(value.Type()).Elem()
		out.Set(cloneReflect(value.Elem()))

		return out
	case reflect.Map:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}

		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		iter := value.MapRange()

		for iter.Next() {
			out.SetMapIndex(cloneReflect(iter.Key()), cloneReflect(iter.Value()))
		}

		return out
	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}

		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())

		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(cloneReflect(value.Index(i)))
		}

		return out
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()

		for i := 0; i < value.Len(); i++ {
			out.Index(i).Set(cloneReflect(value.Index(i)))
		}

		return out
	default:
		return value
	}
}

// jsonValue converts an arbitrary public attribute or detail value into a
// deterministic JSON-safe value.
func jsonValue(value any) any {
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case time.Duration:
		return v.String()
	case time.Time:
		return v.UTC().Format(time.RFC3339Nano)
	case string, bool,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64:
		return v
	case float32:
		return float64(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Sprint(v)
		}

		return v
	case []byte:
		return append([]byte(nil), v...)
	case fmt.Stringer:
		return v.String()
	}

	rv := reflect.ValueOf(value)

	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return nil
		}

		return jsonValue(rv.Elem().Interface())
	case reflect.Interface:
		if rv.IsNil() {
			return nil
		}

		return jsonValue(rv.Elem().Interface())
	case reflect.Map:
		if rv.IsNil() {
			return nil
		}

		if rv.Type().Key().Kind() != reflect.String {
			return fmt.Sprint(value)
		}

		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()

		for iter.Next() {
			out[iter.Key().String()] = jsonValue(iter.Value().Interface())
		}

		return out
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return nil
		}

		out := make([]any, rv.Len())

		for i := 0; i < rv.Len(); i++ {
			out[i] = jsonValue(rv.Index(i).Interface())
		}

		return out
	default:
		return fmt.Sprint(value)
	}
}
