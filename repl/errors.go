package repl

import (
	"fmt"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/jordanbrauer/hex/errors"
)

// ErrorView is the compact canonical error projection rendered in REPL
// transcripts and exposed to hosts through Result, CommandResult, HookEvent,
// and Model.LastError. It carries code, kind, message, structured fields,
// public attrs/details, retryability, and optional model/action context.
// Cause chains and tracebacks stay in local logs and are never displayed.
type ErrorView struct {
	// Code is the stable canonical error code.
	Code errors.Code
	// Kind is the bounded canonical error kind.
	Kind errors.Kind
	// Message is the compact rendered message for trusted local display.
	Message string
	// Fields carries structured validation failures, when present.
	Fields []errors.FieldError
	// Attrs carries public typed attributes, when present.
	Attrs map[string]any
	// Details carries explicitly public extension details, when present.
	Details map[string]any
	// Retryable is the effective retryability hint.
	Retryable bool
	// Model and Action carry model/action context when the error came from
	// a model action.
	Model  string
	Action string
}

// ErrorViewOf projects err into a compact ErrorView. Plain Go errors keep
// their local text and normalize to internal code/kind; canonical and wrapped
// errors keep their envelope metadata.
func ErrorViewOf(err error) *ErrorView {
	if err == nil {
		return nil
	}

	envelope := errors.EnvelopeOf(err)
	view := &ErrorView{
		Code:      envelope.Code,
		Kind:      envelope.Kind,
		Message:   envelope.Message,
		Fields:    envelope.Fields,
		Attrs:     envelope.Attrs,
		Details:   envelope.Details,
		Retryable: envelope.Retryable,
	}

	var context interface {
		Model() string
		Action() string
	}
	if errors.As(err, &context) {
		view.Model = context.Model()
		view.Action = context.Action()
	}

	if !hasCanonicalMetadata(err) || errors.VisibilityOf(err) == errors.VisibilityInternal {
		view.Message = err.Error()
	}

	return view
}

// String renders the compact transcript form: message, code/kind (and
// model/action) metadata, then fields and public attrs/details when present.
func (e *ErrorView) String() string {
	if e == nil {
		return ""
	}

	var b strings.Builder

	b.WriteString(e.Message)
	b.WriteString(e.metadataSuffix())

	if len(e.Fields) > 0 {
		b.WriteString("\n  fields: ")
		b.WriteString(formatFieldErrors(e.Fields))
	}

	if len(e.Attrs) > 0 {
		b.WriteString("\n  attrs: ")
		b.WriteString(formatValues(e.Attrs))
	}

	if len(e.Details) > 0 {
		b.WriteString("\n  details: ")
		b.WriteString(formatValues(e.Details))
	}

	return b.String()
}

func (e *ErrorView) metadataSuffix() string {
	meta := make([]string, 0, 4)
	if e.Code != "" {
		meta = append(meta, "code="+string(e.Code))
	}

	if e.Kind != "" {
		meta = append(meta, "kind="+string(e.Kind))
	}

	if e.Model != "" {
		meta = append(meta, "model="+e.Model)
	}

	if e.Action != "" {
		meta = append(meta, "action="+e.Action)
	}

	if len(meta) == 0 {
		return ""
	}

	return " [" + strings.Join(meta, " ") + "]"
}

func formatFieldErrors(fields []errors.FieldError) string {
	items := make([]string, 0, len(fields))
	for _, field := range fields {
		label := field.Field
		if label == "" && len(field.Path) > 0 {
			label = strings.Join(field.Path, ".")
		}

		if field.Code != "" {
			label += "(" + field.Code + ")"
		}

		item := label
		if field.Message != "" {
			if item != "" {
				item += ": "
			}

			item += field.Message
		}

		items = append(items, item)
	}

	return strings.Join(items, "; ")
}

// FormatError renders err in the compact REPL error form. Plain Go errors keep
// their existing text-only transcript rendering; canonical errors add their
// structured metadata.
func FormatError(err error) string {
	if err == nil {
		return ""
	}

	if !hasCanonicalMetadata(err) {
		return err.Error()
	}

	return ErrorViewOf(err).String()
}

func hasCanonicalMetadata(err error) bool {
	if err == nil {
		return false
	}

	var canonical *errors.Error
	if errors.As(err, &canonical) {
		return true
	}

	var coded errors.Coded
	if errors.As(err, &coded) {
		return true
	}

	var kinded errors.Kinded
	if errors.As(err, &kinded) {
		return true
	}

	var fielded errors.Fielded
	if errors.As(err, &fielded) {
		return true
	}

	var visibility interface {
		Visibility() errors.Visibility
	}

	if errors.As(err, &visibility) {
		return true
	}

	var public interface {
		PublicMessage() string
	}

	return errors.As(err, &public)
}

func formatValues(values map[string]any) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+fmt.Sprint(values[key]))
	}

	return strings.Join(parts, " ")
}

// panicErrorView converts a recovered callback/hook/evaluator panic into a
// local structured view without crashing the Bubble Tea update loop.
func panicErrorView(scope string, recovered any) *ErrorView {
	return &ErrorView{
		Code:    errors.CodeInternal,
		Kind:    errors.KindInternal,
		Message: fmt.Sprintf("%s: panic: %v", scope, recovered),
	}
}

func panicError(scope string, recovered any) error {
	err := errors.Internal(errors.CodeInternal, scope+" panic").
		Wrap(fmt.Errorf("%v", recovered))
	if stack := string(debug.Stack()); stack != "" {
		err = err.WithInternal("repl.stack", stack)
	}

	return err
}
