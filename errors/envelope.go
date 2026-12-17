package errors

import stdErrors "errors"

// ErrorEnvelope is the wire-safe projection of an error. It carries only the
// stable, serializable subset: code, kind, rendered public message, structured
// fields, public attributes and details, and retryability. It never carries Go
// cause chains, stacks, internal-only attributes, or internal metadata.
type ErrorEnvelope struct {
	Code      Code           `json:"code"`
	Kind      Kind           `json:"kind"`
	Message   string         `json:"message"`
	Fields    []FieldError   `json:"fields,omitempty"`
	Attrs     map[string]any `json:"attrs,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
	Retryable bool           `json:"retryable"`
}

// Envelope returns the wire-safe projection of e.
func (e *Error) Envelope() ErrorEnvelope {
	if e == nil {
		return ErrorEnvelope{}
	}

	return envelopeOf(e)
}

// EnvelopeOf projects any error into a wire-safe ErrorEnvelope. Canonical
// errors use their canonical metadata; custom Coded/Fielded errors are
// recognized through their interfaces; plain Go errors normalize to an
// internal envelope with the generic internal message.
func EnvelopeOf(err error) ErrorEnvelope {
	if err == nil {
		return ErrorEnvelope{}
	}

	return envelopeOf(err)
}

// Envelope is a shorthand alias for EnvelopeOf.
func Envelope(err error) ErrorEnvelope {
	return EnvelopeOf(err)
}

func envelopeOf(err error) ErrorEnvelope {
	visibility := VisibilityOf(err)
	if visibility == "" {
		visibility = defaultVisibility(KindOf(err))
	}

	envelope := ErrorEnvelope{
		Code:      CodeOf(err),
		Kind:      KindOf(err),
		Retryable: RetryableOf(err),
	}

	if visibility == VisibilityInternal {
		envelope.Message = DefaultInternalMessage

		return envelope
	}

	envelope.Message = publicMessage(err)
	envelope.Fields = FieldsOf(err)
	envelope.Attrs = sanitizeDetails(AttrsOf(err))
	envelope.Details = sanitizeDetails(DetailsOf(err))

	return envelope
}

func publicMessage(err error) string {
	var carrier interface {
		PublicMessage() string
	}

	if stdErrors.As(err, &carrier) {
		return carrier.PublicMessage()
	}

	return err.Error()
}

func sanitizeDetails(values map[string]any) map[string]any {
	if len(values) == 0 {
		return nil
	}

	out := make(map[string]any, len(values))

	for key, value := range values {
		out[key] = jsonValue(value)
	}

	return out
}

// Map returns the envelope as a plain JSON-friendly map. Code and kind are
// plain strings so the result marshals identically to the struct form.
func (e ErrorEnvelope) Map() map[string]any {
	out := map[string]any{
		"code":      string(e.Code),
		"kind":      string(e.Kind),
		"message":   e.Message,
		"retryable": e.Retryable,
	}

	if len(e.Fields) > 0 {
		out["fields"] = cloneFieldErrors(e.Fields)
	}

	if attrs := sanitizeDetails(e.Attrs); len(attrs) > 0 {
		out["attrs"] = attrs
	}

	if details := sanitizeDetails(e.Details); len(details) > 0 {
		out["details"] = details
	}

	return out
}
