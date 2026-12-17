package lua_test

import (
	"embed"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua/teal"
	browserlua "github.com/jordanbrauer/hex/webtest/browser/lua"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

//go:embed testdata/stub/*.tl
var stubScripts embed.FS

func newBrowserTealSession(t *testing.T) *teal.Session {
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

	module := browserlua.New(browserlua.Bindings{})
	if err := session.AddTypeStub("webtest", module.Stub); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

func TestTypeStub_matchesDescriptor(t *testing.T) {
	module := browserlua.New(browserlua.Bindings{})

	want, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("RenderStub: %v", err)
	}

	if module.Stub != want {
		t.Fatalf("browser webtest stub is stale; regenerate it with `just lua`:\n--- committed ---\n%s\n--- rendered ---\n%s", module.Stub, want)
	}

	if module.Stub != webtestlua.TypeStub {
		t.Fatal("browser webtest module stub drifted from the portable webtest/lua stub")
	}

	bound := browserlua.New(browserlua.Bindings{Driver: newFakeBrowser(allCapabilities())})
	if bound.Stub != module.Stub {
		t.Fatal("bound browser module stub differs from the zero-binding descriptor stub")
	}
}

func TestTypeStub_isValidTeal(t *testing.T) {
	L := glua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	module := browserlua.New(browserlua.Bindings{})
	if err := teal.Check(L, module.Stub, "webtest.d.tl"); err != nil {
		t.Fatalf("browser webtest stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksBrowserSampleScript(t *testing.T) {
	session := newBrowserTealSession(t)

	source, err := stubScripts.ReadFile("testdata/stub/browser_sample.tl")
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}

	out, err := session.Compile(string(source), "browser_sample.tl")
	if err != nil {
		t.Fatalf("Compile browser sample against the generated webtest stub: %v", err)
	}

	if !strings.Contains(out, `require("webtest")`) && !strings.Contains(out, `require('webtest')`) {
		t.Errorf("compiled output does not require the webtest module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedBrowserScript(t *testing.T) {
	session := newBrowserTealSession(t)

	source, err := stubScripts.ReadFile("testdata/stub/browser_type_error.tl")
	if err != nil {
		t.Fatalf("read type error fixture: %v", err)
	}

	_, err = session.Compile(string(source), "browser_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted page:dump assigned to an integer")
	}

	if !strings.Contains(err.Error(), "type error") || !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error = %v, want a type error mentioning string", err)
	}
}

func TestNew_descriptorMatchesPortableSurface(t *testing.T) {
	unbound := browserlua.New(browserlua.Bindings{})
	portable := webtestlua.New(webtestlua.Bindings{})

	if unbound.Name != "webtest" || unbound.Name != portable.Name {
		t.Fatalf("module.Name = %q, want webtest", unbound.Name)
	}

	if len(unbound.Functions()) != len(portable.Functions()) {
		t.Fatalf("function count = %d, want %d", len(unbound.Functions()), len(portable.Functions()))
	}

	if len(unbound.Records()) != len(portable.Records()) {
		t.Fatalf("record count = %d, want %d", len(unbound.Records()), len(portable.Records()))
	}

	wantPageFields := []string{
		"wait_for", "click", "evaluate", "handle_dialog", "screenshot",
		"html", "dump",
	}
	fields := map[string]bool{}
	for _, record := range unbound.Records() {
		if record.Name != "page" {
			continue
		}

		for _, field := range record.Fields {
			fields[field.Name] = true
		}
	}

	for _, want := range wantPageFields {
		if !fields[want] {
			t.Errorf("page record missing browser field %q", want)
		}
	}
}
