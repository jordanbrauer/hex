package model

import (
	"fmt"
	"strings"

	"github.com/jordanbrauer/hex/errors"
)

// FieldError is one structured input validation failure shared with
// hex/errors. It is a type alias so validation helpers and model actions
// expose the exact same field shape, transport-neutral and directly usable as
// an RFC 9457 problem+json extension member.
type FieldError = errors.FieldError

// Error is the structured model/action error type. It wraps a hex/errors
// Error so CodeOf, HTTPStatus, Is, and As from hex/errors work as usual while
// carrying model and action context plus validation field details and optional
// data for RFC 9457 problem mapping. Every projection (HTTP Problem.Model/
// Action, MCP structured error content, Lua attrs/message, CLI bubbled error,
// REPL/BDD views) derives from the same canonical envelope and model/action
// context.
type Error struct {
	base   *errors.Error
	model  string
	action string
	fields []FieldError
	data   map[string]any
}

// Code returns the shared hex/errors code carried by the error.
func (e *Error) Code() errors.Code {
	if e == nil || e.base == nil {
		return errors.CodeInternal
	}

	return e.base.Code()
}

// Error returns the contextualized error message.
func (e *Error) Error() string {
	if e == nil || e.base == nil {
		return ""
	}

	message := e.base.Error()
	context := e.contextLabel()

	switch {
	case context == "":
		return message
	case message == "":
		return context
	default:
		return context + ": " + message
	}
}

// Unwrap exposes the wrapped hex/errors Error so errors.Is, errors.As, and
// CodeOf walk into the shared error taxonomy.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.base
}

// Model returns the model name associated with the error.
func (e *Error) Model() string {
	if e == nil {
		return ""
	}

	return e.model
}

// Action returns the action name associated with the error.
func (e *Error) Action() string {
	if e == nil {
		return ""
	}

	return e.action
}

// Fields returns a copy of the structured validation field errors, or nil when
// the error is not a validation failure. When no model-level fields were
// attached it falls back to the wrapped canonical error's fields.
func (e *Error) Fields() []FieldError {
	if e == nil {
		return nil
	}

	if len(e.fields) > 0 {
		return cloneFieldErrors(e.fields)
	}

	if e.base != nil {
		return e.base.Fields()
	}

	return nil
}

// PublicMessage returns the contextualized message without the local cause
// chain, using the shared internal message when the underlying error is
// internal-only.
func (e *Error) PublicMessage() string {
	if e == nil || e.base == nil {
		return ""
	}

	message := e.base.PublicMessage()
	if e.base.Visibility() == errors.VisibilityInternal {
		return message
	}

	context := e.contextLabel()

	switch {
	case context == "":
		return message
	case message == "":
		return context
	default:
		return context + ": " + message
	}
}

// Visibility returns the underlying hex/errors visibility.
func (e *Error) Visibility() errors.Visibility {
	if e == nil || e.base == nil {
		return errors.VisibilityInternal
	}

	return e.base.Visibility()
}

// Attrs returns a copy of the underlying error's public attributes.
func (e *Error) Attrs() map[string]any {
	if e == nil || e.base == nil {
		return nil
	}

	return e.base.Attrs()
}

// Details returns a copy of the underlying error's public details.
func (e *Error) Details() map[string]any {
	if e == nil || e.base == nil {
		return nil
	}

	return e.base.Details()
}

// IsRetryable returns the underlying error's effective retryability hint.
func (e *Error) IsRetryable() bool {
	if e == nil || e.base == nil {
		return false
	}

	return e.base.IsRetryable()
}

// Data returns a fresh map with the model/action context, structured field
// errors when present, and any extra error data. It is suitable for RFC 9457
// problem extension members without importing an HTTP adapter into model core.
func (e *Error) Data() map[string]any {
	data := make(map[string]any)

	if e == nil {
		return data
	}

	for key, value := range e.data {
		data[key] = value
	}

	if e.model != "" {
		data["model"] = e.model
	}

	if e.action != "" {
		data["action"] = e.action
	}

	if fields := e.Fields(); len(fields) > 0 {
		data["fields"] = fields
	}

	return data
}

func (e *Error) contextLabel() string {
	switch {
	case e.model != "" && e.action != "":
		return fmt.Sprintf("model %s action %s", e.model, e.action)
	case e.model != "":
		return fmt.Sprintf("model %s", e.model)
	case e.action != "":
		return fmt.Sprintf("action %s", e.action)
	default:
		return ""
	}
}

func newModelError(code errors.Code, model, action, message string, cause error) *Error {
	var base *errors.Error

	switch {
	case cause == nil:
		base = errors.New(code, message)
	case message == "":
		var canonical *errors.Error
		switch {
		case errors.As(cause, &canonical) && cause == error(canonical):
			base = canonical
		case errors.As(cause, &canonical):
			base = errors.Wrap(cause, canonical, "")
		default:
			base = errors.Normalize(cause)
		}
	default:
		var target *errors.Error
		if errors.As(cause, &target) {
			base = errors.Wrap(cause, target, "%s", message)
		} else {
			base = errors.Wrap(cause, errors.New(code, ""), "%s", message)
		}
	}

	return &Error{
		base:   base,
		model:  model,
		action: action,
	}
}

func newValidationError(model, action string, fields []FieldError) *Error {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		label := field.Field
		if label == "" && len(field.Path) > 0 {
			label = strings.Join(field.Path, ".")
		}

		if label == "" {
			label = "input"
		}

		message := field.Message
		if message == "" {
			message = field.Code
		}

		if message == "" {
			parts = append(parts, label)
		} else {
			parts = append(parts, label+": "+message)
		}
	}

	err := newModelError(errors.CodeInvalidArgument, model, action,
		"validation failed: "+strings.Join(parts, "; "), nil)
	err.fields = cloneFieldErrors(fields)

	return err
}

func contextualizeError(model, action string, err error) *Error {
	if err == nil {
		return nil
	}

	var existing *Error
	if errors.As(err, &existing) && existing.model == model && existing.action == action {
		return existing
	}

	wrapped := newModelError(errors.CodeOf(err), model, action, "", err)
	if existing != nil {
		wrapped.fields = cloneFieldErrors(existing.fields)
		wrapped.data = cloneAnyMap(existing.data)
	}

	return wrapped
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

func cloneAnyMap(data map[string]any) map[string]any {
	if len(data) == 0 {
		return nil
	}

	out := make(map[string]any, len(data))
	for key, value := range data {
		out[key] = value
	}

	return out
}
