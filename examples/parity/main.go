// Command parity is the canonical typical-app parity fixture for hex.
package main

import (
	"context"
	"os"

	"github.com/jordanbrauer/hex"

	"github.com/jordanbrauer/hex/examples/parity/app"
	"github.com/jordanbrauer/hex/examples/parity/app/command"
)

func main() {
	ctx := context.Background()
	kernel := hex.New()

	if err := app.Bootstrap(ctx, kernel); err != nil {
		panic(err)
	}
	defer func() { _ = kernel.Shutdown(ctx) }()

	os.Exit(command.Execute(kernel))
}
