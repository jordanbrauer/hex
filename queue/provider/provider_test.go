package provider_test

import (
	"context"
	"testing"

	"github.com/jordanbrauer/hex"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/provider"
	queueprovider "github.com/jordanbrauer/hex/queue/provider"
)

func TestProvider_installsTheQueueModuleOnTheSharedEnvironment(t *testing.T) {
	kernel := hex.New()

	// hex/lua/provider binds "lua" during Register, so it must be registered
	// before the queue provider resolves it.
	if err := kernel.Register(&luaprovider.Provider{}, &queueprovider.Provider{}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	envAny, err := kernel.Make("lua")
	if err != nil {
		t.Fatalf("Make lua: %v", err)
	}

	env := envAny.(*hexlua.Environment)

	if got := env.Types()["queue"]; got == "" {
		t.Error("queue has no registered Teal stub")
	}

	err = env.ExecString(`
		local queue = require("queue")

		local id, err = queue.publish("emails", "hello")
		if err ~= nil then error(err) end
		if id == nil or #id == 0 then error("missing id") end
	`, "queue_module.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestProvider_noOpWithoutASharedLuaEnvironment(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(&queueprovider.Provider{}); err != nil {
		t.Fatalf("Register without a lua environment: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap without a lua environment: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if _, err := kernel.Make("lua"); err == nil {
		t.Error("provider bound a lua environment it did not own")
	}
}

// Compile-time confirmation the queue provider still exposes its binding for
// callers that resolve the queue from the container.
var _ provider.Service = (*queueprovider.Provider)(nil)
