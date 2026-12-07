package lua_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	i18nlua "github.com/jordanbrauer/hex/i18n/lua"
	"github.com/jordanbrauer/hex/lua/teal"
)

//go:embed testdata/*.tl
var sampleScripts embed.FS

// newTealSession returns a Teal session with the generated i18n stub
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

	if err := session.AddTypeStub("i18n", i18nlua.TypeStub); err != nil {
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

	if err := teal.Check(L, i18nlua.TypeStub, "i18n.d.tl"); err != nil {
		t.Fatalf("generated i18n stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newTealSession(t)

	out, err := session.Compile(readSample(t, "i18n_sample.tl"), "i18n_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated i18n stub: %v", err)
	}

	if !strings.Contains(out, `require("i18n")`) && !strings.Contains(out, `require('i18n')`) {
		t.Errorf("compiled output does not require the i18n module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedSampleScript(t *testing.T) {
	session := newTealSession(t)

	_, err := session.Compile(readSample(t, "i18n_type_error.tl"), "i18n_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a number where the stub declares i18n.t's msgid as string")
	}

	if !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error does not mention the expected type: %v", err)
	}
}
