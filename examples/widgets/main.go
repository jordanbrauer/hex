package main

import (
	"context"
	"os"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/log"

	"github.com/jordanbrauer/hex/examples/widgets/app"
	"github.com/jordanbrauer/hex/examples/widgets/app/command"
)

func main() {
	os.Exit(run())
}

// run boots the kernel, executes the command tree, and shuts the kernel down
// before returning.
func run() int {
	ctx := context.Background()
	kernel := hex.New()

	if err := app.Bootstrap(ctx, kernel); err != nil {
		log.Fatal("boot", "error", err)
	}

	defer func() {
		if err := kernel.Shutdown(ctx); err != nil {
			log.Error("shutdown", "error", err)
		}
	}()

	return command.Execute(kernel)
}
