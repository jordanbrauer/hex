package lua_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/lua/teal"
	searchlua "github.com/jordanbrauer/hex/search/lua"
)

//go:embed testdata/*.tl
var sampleScripts embed.FS

// newTealSession returns a Teal session with the generated search stub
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

	if err := session.AddTypeStub("search", searchlua.TypeStub); err != nil {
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

	if err := teal.Check(L, searchlua.TypeStub, "search.d.tl"); err != nil {
		t.Fatalf("generated search stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newTealSession(t)

	out, err := session.Compile(readSample(t, "search_sample.tl"), "search_sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated search stub: %v", err)
	}

	if !strings.Contains(out, `require("search")`) && !strings.Contains(out, `require('search')`) {
		t.Errorf("compiled output does not require the search module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedSampleScript(t *testing.T) {
	session := newTealSession(t)

	cases := []struct {
		file string
		want string
	}{
		{file: "search_type_error.tl", want: "expected {string}"},
		{file: "search_document_type_error.tl", want: "record field: id: got integer, expected string"},
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			_, err := session.Compile(readSample(t, tc.file), tc.file)
			if err == nil {
				t.Fatalf("Compile accepted %s, which contradicts the generated stub", tc.file)
			}

			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Compile error does not mention the expected type %q: %v", tc.want, err)
			}
		})
	}
}
