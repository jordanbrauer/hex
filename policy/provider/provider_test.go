package provider_test

import (
	"context"
	"os"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/policy"
	"github.com/jordanbrauer/hex/policy/provider"
	hexprovider "github.com/jordanbrauer/hex/provider"
)

// fixturesDir is the repository's policy testdata directory, which holds the
// RBAC model and policy the Lua tests enforce.
const fixturesDir = "../testdata"

// rbacProvider returns the provider wired to the shared RBAC fixtures.
func rbacProvider() *provider.Provider {
	return &provider.Provider{
		ModelFS:   os.DirFS(fixturesDir),
		ModelFile: "rbac_model.conf",
		Adapter:   policy.NewFileAdapterFS(os.DirFS(fixturesDir), "rbac_policy.csv"),
	}
}

// bootProbe records, from its Boot hook, whether the policy module is
// already on the shared environment. Every provider's Register runs before
// any Boot, so this observes the Register phase without relying on container
// internals.
type bootProbe struct {
	hexprovider.Base
	sawModule bool
}

func (p *bootProbe) Boot(_ context.Context, app hexprovider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		return err
	}

	p.sawModule = env.Types()["policy"] != ""

	return nil
}

func TestProvider_installsTheModuleInTheSharedEnvironment(t *testing.T) {
	probe := &bootProbe{}
	kernel := hex.New()

	if err := kernel.Register(
		&luaprovider.Provider{},
		probe,
		rbacProvider(),
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	if !probe.sawModule {
		t.Error("policy module was not installed during the Register phase")
	}

	env, err := container.Make[*hexlua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("Make(lua): %v", err)
	}

	err = env.ExecString(`
		local policy = require("policy")

		local allowed, err = policy.enforce("alice", "/data", "read")
		if err ~= nil then error(err) end
		if not allowed then error("alice should read /data") end

		local denied, err = policy.enforce("bob", "/data", "write")
		if err ~= nil then error(err) end
		if denied then error("bob should not write /data") end

		local roles, err = policy.roles_for_user("alice")
		if err ~= nil then error(err) end
		if #roles ~= 1 or roles[1] ~= "admin" then
			error("alice roles = " .. tostring(roles[1]))
		end

		local is_admin, err = policy.has_role("alice", "admin")
		if err ~= nil then error(err) end
		if not is_admin then error("alice should be admin") end
	`, "provider_boot.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestProvider_noOpWithoutASharedLuaEnvironment(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(rbacProvider()); err != nil {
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
