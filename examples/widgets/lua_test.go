package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	replprovider "github.com/jordanbrauer/hex/repl/provider"

	"github.com/jordanbrauer/hex/examples/widgets/database/factories"
	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

func TestLua_modelCRUDAndCustomAction(t *testing.T) {
	kernel := bootApp(t)
	luaEnv := luaEnvOf(t, kernel)

	stub := luaEnv.Types()["widgets"]
	if !strings.Contains(stub, "local record widgets") {
		t.Fatalf("widgets Teal stub was not installed:\n%s", stub)
	}

	if !strings.Contains(stub, "publish: function") {
		t.Errorf("widgets Teal stub missing publish action:\n%s", stub)
	}

	if err := luaEnv.ExecString(fixtureString(t, "lua/crud.lua"), "crud.lua"); err != nil {
		t.Fatalf("crud.lua: %v", err)
	}
}

func TestLua_validationErrorsAndRollback(t *testing.T) {
	kernel := bootApp(t)
	luaEnv := luaEnvOf(t, kernel)

	if err := luaEnv.ExecString(fixtureString(t, "lua/errors.lua"), "errors.lua"); err != nil {
		t.Fatalf("errors.lua: %v", err)
	}
}

func TestLua_REPLAndRunCommandUseSharedDispatcher(t *testing.T) {
	kernel := bootApp(t)
	luaEnv := luaEnvOf(t, kernel)

	_, err := factories.NewWidgetFactory(widgetRepositoryOf(t, kernel)).
		State(func(w *widget.Widget) {
			w.ID = "w1"
			w.Name = "Sprocket"
			w.PriceCents = 1200
			w.Status = "draft"
		}).
		Create(t.Context())
	if err != nil {
		t.Fatalf("seed widget through factory: %v", err)
	}

	var out, errOut bytes.Buffer

	luaEnv.SetStdout(&out)

	repl := replprovider.Command(kernel)
	repl.SetArgs([]string{"--mode", "teal"})
	repl.SetIn(strings.NewReader(fixtureString(t, "repl_input.txt")))
	repl.SetOut(&out)
	repl.SetErr(&errOut)

	if err := repl.Execute(); err != nil {
		t.Fatalf("repl command: %v", err)
	}

	if !strings.Contains(out.String(), "Sprocket") {
		t.Errorf("repl output = %q, want seeded widget name", out.String())
	}

	if errOut.Len() > 0 {
		t.Errorf("repl stderr = %q, want empty", errOut.String())
	}

	var runOut bytes.Buffer

	luaEnv.SetStdout(&runOut)

	runCmd := luaprovider.RunCommand(kernel)
	runCmd.SetArgs([]string{filepath.Join(exampleDir(t), "testdata", "lua", "run_script.lua")})
	runCmd.SetOut(io.Discard)
	runCmd.SetErr(io.Discard)

	if err := runCmd.Execute(); err != nil {
		t.Fatalf("run command: %v", err)
	}

	if !strings.Contains(runOut.String(), "Run Widget") {
		t.Errorf("run output = %q, want Run Widget", runOut.String())
	}
}
