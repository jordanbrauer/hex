// Package controller serves the example page and component endpoints.
package controller

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Home serves the example page and the component endpoints.
type Home struct{}

// NewHome constructs a Home controller.
func NewHome() *Home { return &Home{} }

// Index renders the component gallery page. Script values in the root and
// pages directories merge into this map; handler values win on collision.
func (c *Home) Index(ctx *echo.Context) error {
	return ctx.Render(http.StatusOK, "pages/home", map[string]any{
		"Title":       "Component gallery",
		"Heading":     "A fullstack Jade and Lua demo",
		"Message":     "Pug templates render the page; Lua files beside them provide helpers and defaults.",
		"BudgetCents": 12900,
		"Items": []map[string]any{
			{
				"Name":        "Starter kit",
				"Description": "A Pug layout, a page script, and three component directories.",
				"PriceCents":  4250,
				"Status":      "active",
			},
			{
				"Name":        "Component pack",
				"Description": "Each component is a Pug template with its own colocated Lua data file.",
				"PriceCents":  5650,
				"Status":      "paused",
			},
			{
				"Name":        "HTMX bridge",
				"Description": "The page script fetches server-rendered components from their own routes.",
				"PriceCents":  3000,
				"Status":      "retired",
			},
		},
	})
}

// Notification renders the notification component. With no query values the
// component's own Lua data defaults apply; query values override them.
func (c *Home) Notification(ctx *echo.Context) error {
	data := map[string]any{}
	if v := ctx.QueryParam("kind"); v != "" {
		data["kind"] = v
	}
	if v := ctx.QueryParam("message"); v != "" {
		data["message"] = v
	}

	return ctx.Render(http.StatusOK, "components/notification/component", data)
}

// StatusPill renders the status pill component using its directory scope.
func (c *Home) StatusPill(ctx *echo.Context) error {
	data := map[string]any{}
	if v := ctx.QueryParam("status"); v != "" {
		data["status"] = v
	}

	return ctx.Render(http.StatusOK, "components/status-pill/component", data)
}

// StatCard renders the stat card component using its directory scope.
func (c *Home) StatCard(ctx *echo.Context) error {
	data := map[string]any{}
	if v := ctx.QueryParam("label"); v != "" {
		data["label"] = v
	}
	if v := ctx.QueryParam("value"); v != "" {
		data["value"] = v
	}
	if v := ctx.QueryParam("note"); v != "" {
		data["note"] = v
	}

	return ctx.Render(http.StatusOK, "components/stat-card/component", data)
}
