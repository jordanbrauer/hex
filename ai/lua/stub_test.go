package lua_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	ailua "github.com/jordanbrauer/hex/ai/lua"
	"github.com/jordanbrauer/hex/lua/teal"
)

//go:embed testdata/*.tl
var sampleScripts embed.FS

// stub returns the generated Teal source from the ai module descriptor.
func stub(t *testing.T) string {
	t.Helper()

	source := ailua.New(ailua.Bindings{}).Stub
	if source == "" {
		t.Fatal("ai module descriptor carries no Teal stub")
	}

	return source
}

// newTealSession returns a Teal session with the generated ai stub installed
// under the module's require key, the same way hex/lua/repl propagates
// Environment.SetType stubs.
func newTealSession(t *testing.T) *teal.Session {
	t.Helper()

	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	session, err := teal.NewSession(L)
	if err != nil {
		t.Fatalf("teal.NewSession: %v", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	if err := session.AddTypeStub("ai", stub(t)); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

// readSample returns one embedded Teal sample script.
func readSample(t *testing.T, name string) string {
	t.Helper()

	data, err := sampleScripts.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	return string(data)
}

func TestTypeStub_isValidTeal(t *testing.T) {
	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	if err := teal.Check(L, stub(t), "ai.d.tl"); err != nil {
		t.Fatalf("generated ai stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newTealSession(t)

	out, err := session.Compile(readSample(t, "ai_sample.tl"), "ai_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated ai stub: %v", err)
	}

	if !strings.Contains(out, `require("ai")`) && !strings.Contains(out, `require('ai')`) {
		t.Errorf("compiled output does not require the ai module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedArgument(t *testing.T) {
	session := newTealSession(t)

	_, err := session.Compile(readSample(t, "ai_type_error.tl"), "ai_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a number where the stub declares ai.ask's conversation_id argument as string")
	}

	if !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error does not mention the expected type: %v", err)
	}
}
