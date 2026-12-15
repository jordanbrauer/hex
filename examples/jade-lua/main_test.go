package main

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/webtest"

	"github.com/jordanbrauer/hex/examples/jade-lua/app"
)

// TestApp boots the example and exercises the hello-world page and fragment.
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

	t.Run("home renders Pug layout, Lua greeting, mixin, HTMX and Alpine", func(t *testing.T) {
		client.Get("/").
			StatusIs(200).
			See("Jade and Lua").
			See("Hello, world!").
			See("Hello, friend!").
			See(`x-data="{ count: 0 }"`).
			See(`@click="count++"`).
			See(`hx-get="/fragment?name=hex"`).
			See(`hx-target="#fragment"`).
			See(`href="/assets/css/app.css"`).
			See(`src="/assets/js/app.js"`)
	})

	t.Run("fragment uses Lua defaults and query overrides", func(t *testing.T) {
		client.Get("/fragment").
			StatusIs(200).
			See("Hello, friend!")

		client.Get("/fragment?name=hex").
			StatusIs(200).
			See("Hello, hex!")
	})
}
