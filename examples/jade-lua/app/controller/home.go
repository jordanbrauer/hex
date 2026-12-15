// Package controller serves the hello-world page and its HTMX fragment.
package controller

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Home serves the example routes.
type Home struct{}

// NewHome constructs a Home controller.
func NewHome() *Home { return &Home{} }

// Index renders the Pug page. The root Lua scope supplies the greeting data.
func (c *Home) Index(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "pages/home", map[string]any{})
}

// Fragment renders the greeting component for HTMX. A name query parameter
// overrides the Lua default; no query falls back to the script value.
func (c *Home) Fragment(ctx *echo.Context) error {
	data := map[string]any{}
	if name := ctx.QueryParam("name"); name != "" {
		data["name"] = name
	}

	return ctx.Render(http.StatusOK, "partials/greeting", data)
}
