package provider_test

import (
	"context"
	"testing"
	"time"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/cron"
	"github.com/jordanbrauer/hex/cron/provider"
)

func TestProvider_registerBindsSchedulerWithoutStartingIt(t *testing.T) {
	kernel := hex.New()
	p := &provider.Provider{Options: []cron.Option{cron.WithSeconds()}}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if !kernel.Container().Has("scheduler") {
		t.Fatal(`Register did not bind "scheduler"`)
	}

	sched, err := container.Make[*cron.Cron](kernel, "scheduler")
	if err != nil {
		t.Fatalf("Make(scheduler): %v", err)
	}

	ran := make(chan struct{}, 1)

	if err := sched.Schedule("tick", "* * * * * *", func(context.Context) error {
		select {
		case ran <- struct{}{}:
		default:
		}

		return nil
	}); err != nil {
		t.Fatalf("Schedule: %v", err)
	}

	select {
	case <-ran:
		t.Fatal("job ran before Boot; Register must not start the scheduler")
	case <-time.After(1200 * time.Millisecond):
	}

	if err := p.Boot(context.Background(), kernel); err != nil {
		t.Fatalf("Boot: %v", err)
	}

	select {
	case <-ran:
	case <-time.After(2500 * time.Millisecond):
		t.Fatal("job did not run after Boot; Boot must start the scheduler")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := p.Shutdown(ctx, kernel); err != nil {
		t.Errorf("Shutdown error = %v", err)
	}
}

func TestProvider_usesCustomBinding(t *testing.T) {
	kernel := hex.New()
	p := &provider.Provider{Binding: "jobs"}

	if err := p.Register(kernel); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if !kernel.Container().Has("jobs") {
		t.Fatal(`Register did not bind "jobs"`)
	}

	if kernel.Container().Has("scheduler") {
		t.Error(`Register also bound default "scheduler"`)
	}
}

func TestProvider_shutdownBeforeBootIsNoOp(t *testing.T) {
	p := &provider.Provider{}

	if err := p.Shutdown(context.Background(), hex.New()); err != nil {
		t.Errorf("Shutdown error = %v", err)
	}
}
