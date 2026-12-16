package main

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/webtest"

	"github.com/jordanbrauer/hex/examples/pug/app"
)

// TestApp boots the example and exercises the page and HTMX time component.
func TestApp(t *testing.T) {
	kernel := hex.New()
	if err := app.Boot(kernel); err != nil {
		t.Fatalf("boot: %v", err)
	}

	ctx := context.Background()
	if err := kernel.Bootstrap(ctx); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(ctx) })

	client := webtest.New(t, kernel)

	t.Run("home renders Pug layout, mixin, HTMX time component, and Alpine state", func(t *testing.T) {
		client.Get("/").
			StatusIs(200).
			See("Pug with HTMX and Alpine").
			See("Server-rendered templates with layouts, includes, and mixins.").
			See("The time component asks the server for fresh HTML").
			See(`x-data="{ count: 0, open: true }"`).
			See(`@click="count++"`).
			See(`@click="open = !open"`).
			See(`x-show="open"`).
			See(`id="time-component"`).
			See(`hx-get="/time"`).
			See(`hx-target="#time-component"`).
			See(`hx-swap="outerHTML"`).
			See(`href="/assets/css/app.css"`).
			See(`src="/assets/js/app.js"`)
	})

	t.Run("time route renders the component template directly", func(t *testing.T) {
		client.Get("/time").
			StatusIs(200).
			See(`id="time-component"`).
			See(`Server time:`).
			See(`Refresh`).
			See(":")
	})
}
