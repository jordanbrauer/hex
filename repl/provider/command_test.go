package provider_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/env"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	replprovider "github.com/jordanbrauer/hex/repl/provider"
)

func TestCommand_factoryDefinesReplHelpAndModeFlag(t *testing.T) {
	cmd := replprovider.Command(hex.New())

	if cmd.Use != "repl" {
		t.Errorf("Use = %q, want repl", cmd.Use)
	}

	if cmd.Short == "" || cmd.Long == "" {
		t.Error("repl command missing help text")
	}

	for _, want := range []string{"Teal", "Lua", "Fennel", `"fennel"`, "Ctrl+O", "Ctrl+B", "Ctrl+R"} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("repl Long help missing %q:\n%s", want, cmd.Long)
		}
	}

	mode := cmd.Flags().Lookup("mode")
	if mode == nil {
		t.Fatal("repl command has no --mode flag")
	}

	for _, want := range []string{"teal", "tl", "lua", "fennel", "fnl"} {
		if !strings.Contains(mode.Usage, want) {
			t.Errorf("--mode usage missing %q: %s", want, mode.Usage)
		}
	}
}

func TestCommand_scriptedUsesProviderConfigModulesAndModeOverride(t *testing.T) {
	app := bootedApp(t, env.Production,
		&luaprovider.Provider{},
		&configFixtureProvider{fsys: fixtureSub(t, "testdata/config")},
		&usersProvider{},
		replprovider.Repl(replprovider.WithAppName("shop")),
	)

	t.Run("configured lua mode sees domain modules and prod banner", func(t *testing.T) {
		var out, errOut bytes.Buffer

		cmd := replprovider.Command(app)
		cmd.SetIn(strings.NewReader(`require("users").count()` + "\nexit\n"))
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)

		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		for _, want := range []string{"shop repl \u2014 lua mode", "PRODUCTION", "42"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("output missing %q:\n%s", want, out.String())
			}
		}

		if errOut.Len() > 0 {
			t.Errorf("stderr = %q, want empty", errOut.String())
		}
	})

	t.Run("mode flag overrides config", func(t *testing.T) {
		var out, errOut bytes.Buffer

		cmd := replprovider.Command(app)
		cmd.SetArgs([]string{"--mode", "teal"})
		cmd.SetIn(strings.NewReader("1 + 41\nexit\n"))
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)

		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		for _, want := range []string{"shop repl \u2014 teal mode", "42"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("output missing %q:\n%s", want, out.String())
			}
		}
	})

	t.Run("fennel override", func(t *testing.T) {
		var out, errOut bytes.Buffer

		cmd := replprovider.Command(app)
		cmd.SetArgs([]string{"--mode", "fnl"})
		cmd.SetIn(strings.NewReader("(+ 1 2 3)\nexit\n"))
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)

		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		for _, want := range []string{"shop repl \u2014 fennel mode", "6"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("output missing %q:\n%s", want, out.String())
			}
		}
	})
}

func TestCommand_failsWithoutBootedProvider(t *testing.T) {
	t.Run("provider not registered", func(t *testing.T) {
		app := bootedApp(t, env.Test, &luaprovider.Provider{})
		cmd := replprovider.Command(app)
		cmd.SetIn(strings.NewReader("exit\n"))
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SilenceUsage = true

		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "resolve repl provider service") {
			t.Fatalf("Execute error = %v, want resolve repl provider service", err)
		}
	})

	t.Run("provider registered but not booted", func(t *testing.T) {
		app := hex.New(hex.WithEnvironment(env.Test))
		if err := replprovider.Repl().Register(app); err != nil {
			t.Fatalf("Register: %v", err)
		}

		cmd := replprovider.Command(app)
		cmd.SetIn(strings.NewReader("exit\n"))
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SilenceUsage = true

		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "not booted") {
			t.Fatalf("Execute error = %v, want not booted", err)
		}
	})

	t.Run("provider shut down", func(t *testing.T) {
		provider := replprovider.Repl()
		app := bootedApp(t, env.Test, &luaprovider.Provider{}, provider)

		if err := provider.Shutdown(context.Background(), app); err != nil {
			t.Fatalf("Shutdown: %v", err)
		}

		cmd := replprovider.Command(app)
		cmd.SetIn(strings.NewReader("exit\n"))
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SilenceUsage = true

		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "not booted") {
			t.Fatalf("Execute error = %v, want not booted", err)
		}
	})
}
