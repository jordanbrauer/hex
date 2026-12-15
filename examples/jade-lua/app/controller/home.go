// Package controller serves the hello-world page and the HTMX time endpoint.
package controller

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
)

// Home serves the example routes.
type Home struct{}

// NewHome constructs a Home controller.
func NewHome() *Home { return &Home{} }

// Index renders the Pug page with the current time; the greeting comes from
// the root Lua scope.
func (c *Home) Index(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "pages/home", map[string]any{
		"Time": time.Now().Format(time.Kitchen),
	})
}

// Time renders the time component template directly for HTMX to swap into
// its own #time-component target.
func (c *Home) Time(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "components/time/component", map[string]any{
		"Time": time.Now().Format(time.Kitchen),
	})
}
