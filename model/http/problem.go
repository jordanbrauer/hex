package modelhttp

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/model"
)

// Problem is the RFC 9457 application/problem+json response body. Model and
// Action carry the model/action context when the error came from a model
// action; Fields carries structured validation failures for 422 responses.
type Problem struct {
	Type     string             `json:"type"`
	Title    string             `json:"title"`
	Status   int                `json:"status"`
	Detail   string             `json:"detail,omitempty"`
	Instance string             `json:"instance,omitempty"`
	Model    string             `json:"model,omitempty"`
	Action   string             `json:"action,omitempty"`
	Fields   []model.FieldError `json:"fields,omitempty"`
}

type bindError struct {
	detail string
}

func (e *bindError) Error() string { return e.detail }

func (e *bindError) StatusCode() int { return http.StatusBadRequest }

func newBindError(format string, args ...any) error {
	return &bindError{detail: fmt.Sprintf(format, args...)}
}

func writeProblem(c *echo.Context, err error) error {
	if err == nil {
		return nil
	}

	status := problemStatus(err)
	problem := Problem{
		Type:     "about:blank",
		Title:    problemTitle(status),
		Status:   status,
		Detail:   err.Error(),
		Instance: c.Request().URL.Path,
	}

	var modelErr *model.Error
	if errors.As(err, &modelErr) {
		problem.Model = modelErr.Model()
		problem.Action = modelErr.Action()
		problem.Fields = modelErr.Fields()
	}

	data, marshalErr := json.Marshal(problem)
	if marshalErr != nil {
		return marshalErr
	}

	if c.Request().Method == http.MethodHead {
		return c.NoContent(status)
	}

	return c.Blob(status, echo.MIMEApplicationProblemJSON, data)
}

func problemStatus(err error) int {
	var modelErr *model.Error
	if errors.As(err, &modelErr) {
		if len(modelErr.Fields()) > 0 {
			return http.StatusUnprocessableEntity
		}
	}

	if status := echo.StatusCode(err); status != 0 {
		return status
	}

	return errors.HTTPStatus(err)
}

func problemTitle(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "Bad Request"
	case http.StatusUnauthorized:
		return "Unauthorized"
	case http.StatusForbidden:
		return "Forbidden"
	case http.StatusNotFound:
		return "Not Found"
	case http.StatusConflict:
		return "Conflict"
	case http.StatusUnprocessableEntity:
		return "Validation Failed"
	case http.StatusTooManyRequests:
		return "Too Many Requests"
	case http.StatusServiceUnavailable:
		return "Service Unavailable"
	case http.StatusGatewayTimeout:
		return "Gateway Timeout"
	default:
		if title := http.StatusText(status); title != "" {
			return title
		}

		return "Internal Server Error"
	}
}
