package main

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/webtest"

	"github.com/jordanbrauer/hex/examples/jade-lua/app"
)

// TestApp boots the example and exercises the Pug/Lua page and component
// endpoints through the real HTTP stack.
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

	t.Run("home renders root and page Lua scope", func(t *testing.T) {
		client.Get("/").
			StatusIs(200).
			See("Jade &amp; Lua").
			See("A fullstack Jade and Lua demo").
			See("Component gallery").
			See("$42.50").
			See("$129.00").
			See("3 widgets").
			See("Pug and Lua, without a component registry").
			See("/assets/css/app.css").
			See("/assets/js/app.js").
			See(`x-data="{ clicks: 0 }"`).
			See(`@click="clicks++"`).
			See(`hx-get="/components/notification?kind=success`).
			See(`hx-trigger="load"`).
			Find("article.card").Count(3)
	})

	t.Run("notification component uses Lua defaults and handler overrides", func(t *testing.T) {
		client.Get("/components/notification").
			StatusIs(200).
			See("Notice").
			See("Colocated Lua values supply defaults; handler map data overrides them.").
			See(`x-data="{ open: true }"`).
			See(`@click="open = false"`)

		client.Get("/components/notification?kind=warning&message=Careful%20now").
			StatusIs(200).
			See("Warning").
			See("Careful now")
	})

	t.Run("status pill component uses its directory scope", func(t *testing.T) {
		client.Get("/components/status-pill").
			StatusIs(200).
			See("Active").
			Find(".status-active").Exists()

		client.Get("/components/status-pill?status=paused").
			StatusIs(200).
			See("Paused").
			Find(".status-paused").Exists()
	})

	t.Run("stat card component merges defaults and query data", func(t *testing.T) {
		client.Get("/components/stat-card").
			StatusIs(200).
			See("Components").
			See("Rendered from a Pug template and a Lua file in this directory.").
			Find(".stat-value").Exists()

		client.Get("/components/stat-card?label=Widgets&value=7&note=Custom%20note").
			StatusIs(200).
			See("Widgets").
			See("Custom note")
	})

	t.Run("page uses the scaffolded asset contract", func(t *testing.T) {
		client.Get("/").
			StatusIs(200).
			See(`href="/assets/css/app.css"`).
			See(`src="/assets/js/app.js"`)
	})
}
