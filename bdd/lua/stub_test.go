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
