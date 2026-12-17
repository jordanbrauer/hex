package lua_test

import (
	"embed"
	"io/fs"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/bdd"
	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
)

//go:embed testdata/acceptance
var acceptanceFS embed.FS

//go:embed testdata/registration
var registrationFS embed.FS

//go:embed testdata/invalid
var invalidFS embed.FS

//go:embed testdata/typeerror
var typeErrorFS embed.FS

//go:embed testdata/error
var errorFS embed.FS

//go:embed testdata/tags
var tagsFS embed.FS

//go:embed testdata/goapi
var goAPIFS embed.FS

//go:embed testdata/webtest
var webBDDFS embed.FS

//go:embed testdata/globals
var globalsFS embed.FS

//go:embed testdata/globalerrors
var globalErrorsFS embed.FS

func TestNew_descriptorExposesAuthoringSurface(t *testing.T) {
	module := bddlua.New(bddlua.Bindings{})

	if module.Name != "bdd" {
		t.Fatalf("module.Name = %q, want bdd", module.Name)
	}

	if module.Short == "" || module.Long == "" || module.Stub == "" || module.StubDoc == "" {
		t.Errorf("module docs/stub metadata not populated: %+v", module)
	}

	funcs := module.Functions()
	names := make([]string, len(funcs))

	for i, fn := range funcs {
		names[i] = fn.Name
		if fn.Doc == "" {
			t.Errorf("function %q has no doc", fn.Name)
		}

		if len(fn.Params) != 3 {
			t.Errorf("%s params = %+v, want expr, fn, options", fn.Name, fn.Params)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns = %v, want (boolean, string)", fn.Name, fn.Returns)
		}
	}

	if got := strings.Join(names, ","); got != "given,when,then,step" {
		t.Fatalf("module functions = %s, want given,when,then,step", got)
	}

	records := module.Records()
	if len(records) != 1 || records[0].Name != "step_options" {
		t.Fatalf("module records = %+v, want step_options", records)
	}

	recordFields := []string{records[0].Fields[0].Name, records[0].Fields[1].Name}
	if got := strings.Join(recordFields, ","); got != "docstring,table" {
		t.Errorf("step_options fields = %s, want docstring,table", got)
	}
}

func TestModule_unboundCallsReturnErrorTuple(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	if err := bddlua.New(bddlua.Bindings{}).Install(env); err != nil {
		t.Fatalf("Install: %v", err)
	}

	err := env.ExecString(`
		local bdd = require("bdd")
		local ok, err = bdd.given("^x$", function() end)
		if ok ~= nil then error("ok = " .. tostring(ok)) end
		if type(err) ~= "table" or err.code ~= "internal" or not string.find(tostring(err), "no suite", 1, true) then
			error("unexpected err: " .. tostring(err))
		end
	`, "unbound.lua")
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

func TestNewSuiteFS_registrationAPIAliasesAndErrors(t *testing.T) {
	sub, err := fs.Sub(registrationFS, "testdata/registration")
	if err != nil {
		t.Fatal(err)
	}

	probe := hexlua.NewModule("probe").
		Func("add", func(c *hexlua.Call) (hexlua.Value, error) {
			a, err := c.Number(1)
			if err != nil {
				return nil, err
			}

			b, err := c.Number(2)
			if err != nil {
				return nil, err
			}

			return a + b, nil
		},
			hexlua.Params(
				hexlua.Required("a", "number"),
				hexlua.Required("b", "number"),
			),
			hexlua.Returns("number", "string"),
		)

	scenarios := 0
	suite, err := bddlua.NewSuiteFS(t, sub,
		bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
		bddlua.WithModules(probe),
	)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	suite.Run()

	if scenarios != 2 {
		t.Errorf("ran %d scenarios, want 2", scenarios)
	}
}

func newGoStepFunc(records *[]int) func(bdd.StepTest, bdd.Context, int) {
	return func(_ bdd.StepTest, _ bdd.Context, n int) {
		*records = append(*records, n)
	}
}

func TestNewSuiteFS_globalDSLRunsAliasesOptionsStateAndModuleCompat(t *testing.T) {
	sub, err := fs.Sub(globalsFS, "testdata/globals")
	if err != nil {
		t.Fatal(err)
	}

	scenarios := 0
	suite, err := bddlua.NewSuiteFS(t, sub,
		bddlua.WithBeforeScenario(func(bdd.Context) { scenarios++ }),
	)
	if err != nil {
		t.Fatalf("NewSuiteFS: %v", err)
	}

	suite.Run()

	if scenarios != 4 {
		t.Errorf("ran %d scenarios, want 4", scenarios)
	}
}

func TestLoadFS_installsGlobalStepDSLInEverySuiteEnvironment(t *testing.T) {
	sub, err := fs.Sub(acceptanceFS, "testdata/acceptance")
	if err != nil {
		t.Fatal(err)
	}

	setups := 0

	suites, err := bddlua.LoadFS(t, sub, bddlua.WithSetup(func(env *hexlua.Environment) error {
		setups++

		for _, name := range []string{"Given", "When", "Then", "Step"} {
			if got := env.GetGlobal(name).Type(); got != glua.LTFunction {
				t.Errorf("global %s type = %s, want function", name, got)
			}
		}

		return nil
	}))
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}

	if setups != len(suites) || setups != 4 {
		t.Errorf("setup ran %d times for %d suites, want 4", setups, len(suites))
	}
}

func TestBindings_installGlobalsUnboundRaisesImmediateLuaError(t *testing.T) {
	for _, name := range []string{"Given", "When", "Then", "Step"} {
		t.Run(name, func(t *testing.T) {
			env := hexlua.New()
			t.Cleanup(func() { _ = env.Close() })

			if err := (bddlua.Bindings{}).InstallGlobals(env); err != nil {
				t.Fatalf("InstallGlobals: %v", err)
			}

			err := env.ExecString(name+`("^x$", function() end)`, "unbound.lua")
			if err == nil {
				t.Fatal("unbound global registration succeeded")
			}

			for _, want := range []string{"unbound.lua:1", name, "no suite", "stack traceback"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v, want mention of %q", err, want)
				}
			}
		})
	}

	if err := (bddlua.Bindings{}).InstallGlobals(nil); err == nil {
		t.Error("InstallGlobals accepted a nil environment")
	}
}

func TestNewSuiteFS_globalRegistrationErrorsFailLoadWithPathLineAndTraceback(t *testing.T) {
	cases := map[string][]string{
		"badregex":      {"invalid step expression", "("},
		"missingcb":     {"expected function, got nothing"},
		"nonfunction":   {"expected function, got string"},
		"unknownoption": {"unknown field", "nope"},
		"badoptiontype": {"want boolean, got string"},
		"toomany":       {"capture groups", "at most 8"},
	}

	for name, wants := range cases {
		t.Run(name, func(t *testing.T) {
			sub, err := fs.Sub(globalErrorsFS, "testdata/globalerrors/"+name)
			if err != nil {
				t.Fatal(err)
			}

			for label, load := range map[string]func() error{
				"NewSuiteFS": func() error {
					_, err := bddlua.NewSuiteFS(t, sub)
					return err
				},
				"LoadFS": func() error {
					_, err := bddlua.LoadFS(t, sub)
					return err
				},
			} {
				t.Run(label, func(t *testing.T) {
					err := load()
					if err == nil {
						t.Fatal("expected a global registration error, got nil")
					}

					text := err.Error()
					for _, want := range append([]string{"features/steps/broken.lua:2", "stack traceback"}, wants...) {
						if !strings.Contains(text, want) {
							t.Errorf("error = %v, want mention of %q", err, want)
						}
					}
				})
			}
		})
	}
}
