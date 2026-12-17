package lua_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	errorslua "github.com/jordanbrauer/hex/errors/lua"
	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua/teal"
)

//go:embed testdata/*.tl
var tealFixtures embed.FS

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

	if err := session.AddTypeStub("errors", errorslua.TypeStub); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

func readFixture(t *testing.T, name string) string {
	t.Helper()

	data, err := tealFixtures.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	return string(data)
}

func TestTypeStub_matchesDescriptor(t *testing.T) {
	module := errorslua.New(errorslua.Bindings{})

	want, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("RenderStub: %v", err)
	}

	if module.Stub != want {
		t.Fatalf("committed errors.d.tl is stale; regenerate it with `just lua`:\n--- committed ---\n%s\n--- rendered ---\n%s", module.Stub, want)
	}
}

func TestTypeStub_isValidTeal(t *testing.T) {
	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	if err := teal.Check(L, errorslua.TypeStub, "errors.d.tl"); err != nil {
		t.Fatalf("generated errors stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newTealSession(t)

	out, err := session.Compile(readFixture(t, "errors_sample.tl"), "errors_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated errors stub: %v", err)
	}

	if !strings.Contains(out, `require("errors")`) && !strings.Contains(out, `require('errors')`) {
		t.Errorf("compiled output does not require the errors module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedScripts(t *testing.T) {
	cases := map[string]string{
		"testdata/errors_type_error.tl":         "string",
		"testdata/errors_type_error_options.tl": "boolean",
	}

	for fixture, want := range cases {
		t.Run(fixture, func(t *testing.T) {
			session := newTealSession(t)

			_, err := session.Compile(readFixture(t, strings.TrimPrefix(fixture, "testdata/")), fixture)
			if err == nil {
				t.Fatalf("Compile accepted a mistyped %s script", fixture)
			}

			if !strings.Contains(err.Error(), want) {
				t.Errorf("Compile error does not mention %q: %v", want, err)
			}
		})
	}
}
