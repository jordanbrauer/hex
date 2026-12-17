package lua_test

import (
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua/teal"
	repllua "github.com/jordanbrauer/hex/repl/lua"
)

func TestTypeStub_matchesDescriptor(t *testing.T) {
	module := repllua.NewModule(repllua.Bindings{})

	want, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("RenderStub: %v", err)
	}

	if module.Stub != want {
		t.Fatalf("committed repl.d.tl is stale; regenerate it from NewModule:\n--- committed ---\n%s\n--- rendered ---\n%s", module.Stub, want)
	}
}

func TestTypeStub_isValidTeal(t *testing.T) {
	L := glua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	module := repllua.NewModule(repllua.Bindings{})
	if err := teal.Check(L, module.Stub, "repl.d.tl"); err != nil {
		t.Fatalf("generated repl stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newReplTealSession(t)

	source, err := fixtureFS.ReadFile("testdata/stub/repl_sample.tl")
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}

	out, err := session.Compile(string(source), "repl_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against repl stub: %v", err)
	}

	if !strings.Contains(out, `require("repl")`) && !strings.Contains(out, `require('repl')`) {
		t.Errorf("compiled output does not require repl module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedSampleScript(t *testing.T) {
	session := newReplTealSession(t)

	source, err := fixtureFS.ReadFile("testdata/stub/repl_type_error.tl")
	if err != nil {
		t.Fatalf("read type error fixture: %v", err)
	}

	_, err = session.Compile(string(source), "repl_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a string where the stub declares a boolean tuple")
	}

	if !strings.Contains(err.Error(), "boolean") {
		t.Errorf("Compile error does not mention expected boolean type: %v", err)
	}
}

func newReplTealSession(t *testing.T) *teal.Session {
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

	module := repllua.NewModule(repllua.Bindings{})
	if err := session.AddTypeStub("repl", module.Stub); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}
