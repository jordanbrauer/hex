package lua_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/lua/teal"
	policylua "github.com/jordanbrauer/hex/policy/lua"
)

//go:embed testdata/*.tl
var sampleScripts embed.FS

// newTealSession returns a Teal session with the generated policy stub
// installed under the module's require key, the same way hex/lua/repl
// propagates Environment.SetType stubs.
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

	if err := session.AddTypeStub("policy", policylua.TypeStub); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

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

	if err := teal.Check(L, policylua.TypeStub, "policy.d.tl"); err != nil {
		t.Fatalf("generated policy stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newTealSession(t)

	out, err := session.Compile(readSample(t, "policy_sample.tl"), "policy_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated policy stub: %v", err)
	}

	if !strings.Contains(out, `require("policy")`) && !strings.Contains(out, `require('policy')`) {
		t.Errorf("compiled output does not require the policy module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedSampleScript(t *testing.T) {
	session := newTealSession(t)

	_, err := session.Compile(readSample(t, "policy_type_error.tl"), "policy_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a boolean where the stub declares policy.has_role's role as string")
	}

	if !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error does not mention the expected type: %v", err)
	}
}
