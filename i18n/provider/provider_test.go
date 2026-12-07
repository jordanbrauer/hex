package provider_test

import (
	"context"
	"os"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/i18n"
	i18nprovider "github.com/jordanbrauer/hex/i18n/provider"
	hexlua "github.com/jordanbrauer/hex/lua"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/provider"
)

// newProvider returns a provider configured from the package's on-disk
// gettext fixtures (i18n/testdata), with "messages" as the primary domain and
// "errors" as the secondary one. SkipDefault keeps the package-level default
// translator untouched across tests.
func newProvider() *i18nprovider.Provider {
	return &i18nprovider.Provider{
		FS:          os.DirFS("../testdata"),
		Languages:   []string{"en", "es"},
		Domains:     []string{"messages", "errors"},
		Fallback:    "en",
		SkipDefault: true,
	}
}

// bootProbe records, from its Boot hook, whether the i18n module is already
// on the shared environment. Register hooks all run before any Boot hook, so
// this observes the Register phase without relying on container internals.
type bootProbe struct {
	provider.Base
	sawModule bool
}

func (p *bootProbe) Boot(_ context.Context, app provider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil {
		return err
	}

	p.sawModule = env.Types()["i18n"] != ""

	return nil
}

func TestProvider_installsTheModuleInTheSharedEnvironment(t *testing.T) {
	probe := &bootProbe{}
	kernel := hex.New()

	if err := kernel.Register(
		&luaprovider.Provider{},
		probe,
		newProvider(),
	); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	// Every provider's Register runs before any Boot, so a Boot-phase
	// observation proves the module was installed during Register.
	if !probe.sawModule {
		t.Error("i18n module was not installed during the Register phase")
	}

	env, err := container.Make[*hexlua.Environment](kernel, "lua")
	if err != nil {
		t.Fatalf("Make(lua): %v", err)
	}

	err = env.ExecString(`
		local i18n = require("i18n")

		local ok, err = i18n.use("es")
		if err ~= nil then error(err) end
		if not ok then error("use(es) ok=false") end

		local hello, err = i18n.t("Hello, world")
		if err ~= nil then error(err) end
		if hello ~= "Hola, mundo" then error("t = " .. tostring(hello)) end

		local missing, err = i18n.td("errors", "not found")
		if err ~= nil then error(err) end
		if missing ~= "no encontrado" then error("td = " .. tostring(missing)) end
	`, "provider_boot.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestProvider_noOpWithoutASharedLuaEnvironment(t *testing.T) {
	kernel := hex.New()

	if err := kernel.Register(newProvider()); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	t.Cleanup(func() { _ = kernel.Shutdown(context.Background()) })

	// No shared environment exists: the provider did not bind one, and
	// hex/i18n stays fully usable without Lua.
	if _, err := container.Make[*hexlua.Environment](kernel, "lua"); err == nil {
		t.Error("a lua environment was bound without hex/lua/provider")
	}

	tr, err := container.Make[*i18n.Translator](kernel, "translator")
	if err != nil {
		t.Fatalf("Make(translator): %v", err)
	}

	if err := tr.Use("es"); err != nil {
		t.Fatalf("Use(es): %v", err)
	}

	if got := tr.T("Hello, world"); got != "Hola, mundo" {
		t.Errorf("T = %q, want Hola, mundo", got)
	}
}
