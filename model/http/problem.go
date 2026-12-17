package modelhttp

import (
	"fmt"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/web"
)

// Problem is the RFC 9457 application/problem+json response body shared with
// hex/web. Model and Action carry the model/action context when an error came
// from a model action; Fields carries structured validation failures; Code,
// Kind, Retryable, Attrs, and Details come from the canonical hex/errors
// envelope. It is a type alias so callers decoding model/http problems see the
// same shape as every other hex HTTP error.
type Problem = web.Problem

func newBindError(format string, args ...any) error {
	return errors.Invalid(
		errors.Code("model.http.invalid_request"),
		fmt.Sprintf(format, args...),
	)
}
