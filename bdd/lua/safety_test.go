package lua_test

import (
	"embed"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	"github.com/jordanbrauer/hex/errors"
	hexlua "github.com/jordanbrauer/hex/lua"
)

//go:embed testdata/callbackpanic
var callbackPanicFS embed.FS

func TestStep_callbackPanicAndStructuredErrorsReportTracebacks(t *testing.T) {
	if os.Getenv("BDD_LUA_HELPER") == "callbackpanic" {
		sub, err := fs.Sub(callbackPanicFS, "testdata/callbackpanic")
		if err != nil {
			t.Fatal(err)
		}

		probe := hexlua.NewModule("probe").Func("explode", func(*hexlua.Call) (hexlua.Value, error) {
			panic("handler exploded")
		})

		suites, err := bddlua.LoadFS(t, sub,
			bddlua.WithModules(probe),
			bddlua.WithSetup(func(env *hexlua.Environment) error {
				env.L.SetGlobal("raise_structured", env.L.NewFunction(func(L *glua.LState) int {
					value := hexlua.ErrorToLua(L, errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
						With("sku", "A-1").
						WithFields(errors.FieldError{
							Field:   "sku",
							Path:    []string{"items", "sku"},
							Code:    "min",
							Message: "too few",
						}).
						WithDetail("warehouse", "west"))
					L.Push(value)

					return 1
				}))

				return nil
			}),
		)
		if err != nil {
			t.Fatalf("LoadFS: %v", err)
		}

		for _, suite := range suites {
			suite.Run()
		}

		return
	}

	//nolint:gosec // G204: os.Args[0] is the test binary and the helper name is fixed.
	cmd := exec.Command(os.Args[0], "-test.run=^TestStep_callbackPanicAndStructuredErrorsReportTracebacks$", "-test.v")
	cmd.Env = append(os.Environ(), "BDD_LUA_HELPER=callbackpanic")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("helper test unexpectedly passed:\n%s", out)
	}

	text := string(out)
	for _, want := range []string{
		"handler exploded",
		"insufficient stock for A-1",
		"widget.out_of_stock",
		"kind=conflict",
		"fields: sku(min): too few",
		"attrs: sku=A-1",
		"details: warehouse=west",
		"features/steps/panic.lua",
		"stack traceback",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("failure output missing %q:\n%s", want, text)
		}
	}
}
