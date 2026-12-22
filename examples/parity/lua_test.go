package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	replprovider "github.com/jordanbrauer/hex/repl/provider"

	"github.com/jordanbrauer/hex/examples/parity/database/factories"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
)

func TestLua_modelCRUDAndStubs(t *testing.T) {
	kernel := bootApp(t)
	luaEnv := luaEnvOf(t, kernel)

	projectsStub := luaEnv.Types()["projects"]
	if !strings.Contains(projectsStub, "local record projects") {
		t.Fatalf("projects Teal stub was not installed:\n%s", projectsStub)
	}

	if !strings.Contains(projectsStub, "index: function") {
		t.Errorf("projects Teal stub missing index action:\n%s", projectsStub)
	}

	tasksStub := luaEnv.Types()["tasks"]
	if !strings.Contains(tasksStub, "local record tasks") {
		t.Fatalf("tasks Teal stub was not installed:\n%s", tasksStub)
	}

	if !strings.Contains(tasksStub, "store: function") {
		t.Errorf("tasks Teal stub missing store action:\n%s", tasksStub)
	}

	if err := luaEnv.ExecString(fixtureString(t, "lua/crud.lua"), "crud.lua"); err != nil {
		t.Fatalf("crud.lua: %v", err)
	}
}

func TestLua_validationErrors(t *testing.T) {
	kernel := bootApp(t)
	luaEnv := luaEnvOf(t, kernel)

	if err := luaEnv.ExecString(fixtureString(t, "lua/errors.lua"), "errors.lua"); err != nil {
		t.Fatalf("errors.lua: %v", err)
	}
}

func TestLua_REPLAndRunCommandUseSharedDispatcher(t *testing.T) {
	kernel := bootApp(t)
	luaEnv := luaEnvOf(t, kernel)

	_, err := factories.NewProjectFactory(projectRepoOf(t, kernel), factories.DefaultSeed).
		State(func(p *work.Project) {
			p.ID = "p1"
			p.Name = "Sprocket"
			p.Status = "active"
			p.Description = "seeded"
		}).Create(t.Context())
	if err != nil {
		t.Fatalf("create project: %v", err)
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
		t.Errorf("repl output = %q, want seeded project name", out.String())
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

	if !strings.Contains(runOut.String(), "Run Project") {
		t.Errorf("run output = %q, want Run Project", runOut.String())
	}
}
