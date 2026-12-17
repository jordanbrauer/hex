package lua_test

import (
	"embed"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	bddlua "github.com/jordanbrauer/hex/bdd/lua"
	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua/teal"
)

//go:embed testdata/stub/*.tl
var stubScripts embed.FS

func newBDDTealSession(t *testing.T) *teal.Session {
	t.Helper()

	L := glua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	session, err := teal.NewSession(L)
	if err != nil {
		t.Fatalf("teal.NewSession: %v", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	module := bddlua.New(bddlua.Bindings{})
	if err := session.AddTypeStub("bdd", module.Stub); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

func TestTypeStub_matchesDescriptor(t *testing.T) {
	module := bddlua.New(bddlua.Bindings{})

	want, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("RenderStub: %v", err)
	}

	if module.Stub != want {
		t.Fatalf("committed bdd.d.tl is stale; regenerate it with `just lua`:\n--- committed ---\n%s\n--- rendered ---\n%s", module.Stub, want)
	}
}

func TestTypeStub_isValidTeal(t *testing.T) {
	L := glua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	module := bddlua.New(bddlua.Bindings{})
	if err := teal.Check(L, module.Stub, "bdd.d.tl"); err != nil {
		t.Fatalf("generated bdd stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleStepFile(t *testing.T) {
	session := newBDDTealSession(t)

	source, err := stubScripts.ReadFile("testdata/stub/bdd_sample.tl")
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}

	out, err := session.Compile(string(source), "bdd_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated bdd stub: %v", err)
	}

	if !strings.Contains(out, `require("bdd")`) && !strings.Contains(out, `require('bdd')`) {
		t.Errorf("compiled output does not require the bdd module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedStepFile(t *testing.T) {
	session := newBDDTealSession(t)

	source, err := stubScripts.ReadFile("testdata/stub/bdd_type_error.tl")
	if err != nil {
		t.Fatalf("read type error fixture: %v", err)
	}

	_, err = session.Compile(string(source), "bdd_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a number where the stub declares expr as string")
	}

	if !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error does not mention the expected type: %v", err)
	}
}

// addBDDGlobals loads the ambient global declaration prelude into a Teal
// session so step sources can type-check without require("bdd").
func addBDDGlobals(t *testing.T, session *teal.Session) {
	t.Helper()

	if _, err := session.Compile(bddlua.GlobalTypeStub, "bdd_globals.d.tl"); err != nil {
		t.Fatalf("Compile global prelude: %v", err)
	}
}

func TestGlobalTypeStub_isValidTeal(t *testing.T) {
	L := glua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	if err := teal.Check(L, bddlua.GlobalTypeStub, "bdd_globals.d.tl"); err != nil {
		t.Fatalf("ambient global stub is not valid Teal: %v", err)
	}

	for _, want := range []string{
		"global record step_options",
		"global Given: function(expr: string, fn: (function(...: any)), options: step_options)",
		"global When: function(expr: string, fn: (function(...: any)), options: step_options)",
		"global Then: function(expr: string, fn: (function(...: any)), options: step_options)",
		"global Step: function(expr: string, fn: (function(...: any)), options: step_options)",
	} {
		if !strings.Contains(bddlua.GlobalTypeStub, want) {
			t.Errorf("GlobalTypeStub missing %q:\n%s", want, bddlua.GlobalTypeStub)
		}
	}
}

func TestGlobalTypeStub_typechecksSampleStepFileWithoutRequire(t *testing.T) {
	session := newBDDTealSession(t)
	addBDDGlobals(t, session)

	source, err := stubScripts.ReadFile("testdata/stub/global_sample.tl")
	if err != nil {
		t.Fatalf("read global sample: %v", err)
	}

	out, err := session.Compile(string(source), "global_sample.tl")
	if err != nil {
		t.Fatalf("Compile global sample against ambient declarations: %v", err)
	}

	if strings.Contains(out, `require("bdd")`) || strings.Contains(out, `require('bdd')`) {
		t.Errorf("compiled global sample unexpectedly requires bdd:\n%s", out)
	}

	for _, want := range []string{"Given(", "When(", "Then(", "Step("} {
		if !strings.Contains(out, want) {
			t.Errorf("compiled output missing %q:\n%s", want, out)
		}
	}
}

func TestGlobalTypeStub_rejectsMistypedGlobalCalls(t *testing.T) {
	cases := map[string]string{
		"testdata/stub/global_type_error.tl":          "string",
		"testdata/stub/global_type_error_options.tl":  "boolean",
		"testdata/stub/global_type_error_callback.tl": "function",
	}

	for fixture, want := range cases {
		t.Run(fixture, func(t *testing.T) {
			session := newBDDTealSession(t)
			addBDDGlobals(t, session)

			source, err := stubScripts.ReadFile(fixture)
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}

			_, err = session.Compile(string(source), fixture)
			if err == nil {
				t.Fatalf("Compile accepted %s", fixture)
			}

			if !strings.Contains(err.Error(), "type error") || !strings.Contains(err.Error(), want) {
				t.Errorf("Compile error = %v, want type error mentioning %q", err, want)
			}
		})
	}
}
