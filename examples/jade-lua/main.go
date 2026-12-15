// Package main runs the jade-lua example app.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/log"

	"github.com/jordanbrauer/hex/examples/jade-lua/app"
)

func main() {
	os.Exit(run())
}

// run boots the kernel, starts the web server, and waits for Ctrl+C so the
// deferred Shutdown can drain the server cleanly.
func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	kernel := hex.New()
	if err := app.Bootstrap(ctx, kernel); err != nil {
		stop()
		log.Error("boot", "error", err)

		return 1
	}

	defer func() {
		if err := kernel.Shutdown(context.Background()); err != nil {
			log.Error("shutdown", "error", err)
		}
	}()

	log.Info("jade-lua example ready at http://localhost:8080 (Ctrl+C to stop)")
	<-ctx.Done()

	return 0
}
