package lua_test

import (
	"embed"
	"strings"
	"testing"

	glua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua/teal"
	webtestlua "github.com/jordanbrauer/hex/webtest/lua"
)

//go:embed testdata/stub/*.tl
var stubScripts embed.FS

func newWebtestTealSession(t *testing.T) *teal.Session {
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

	module := webtestlua.New(webtestlua.Bindings{})
	if err := session.AddTypeStub("webtest", module.Stub); err != nil {
		t.Fatalf("AddTypeStub: %v", err)
	}

	return session
}

func TestTypeStub_matchesDescriptor(t *testing.T) {
	module := webtestlua.New(webtestlua.Bindings{})

	want, err := gen.RenderStub(module)
	if err != nil {
		t.Fatalf("RenderStub: %v", err)
	}

	if module.Stub != want {
		t.Fatalf("committed webtest.d.tl is stale; regenerate it with `just lua`:\n--- committed ---\n%s\n--- rendered ---\n%s", module.Stub, want)
	}
}

func TestTypeStub_isValidTeal(t *testing.T) {
	L := glua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	module := webtestlua.New(webtestlua.Bindings{})
	if err := teal.Check(L, module.Stub, "webtest.d.tl"); err != nil {
		t.Fatalf("generated webtest stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newWebtestTealSession(t)

	source, err := stubScripts.ReadFile("testdata/stub/sample.tl")
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}

	out, err := session.Compile(string(source), "sample.tl")
	if err != nil {
		t.Fatalf("Compile sample against the generated webtest stub: %v", err)
	}

	if !strings.Contains(out, `require("webtest")`) && !strings.Contains(out, `require('webtest')`) {
		t.Errorf("compiled output does not require the webtest module:\n%s", out)
	}
}

func TestTypeStub_rejectsMistypedScript(t *testing.T) {
	session := newWebtestTealSession(t)

	source, err := stubScripts.ReadFile("testdata/stub/type_error.tl")
	if err != nil {
		t.Fatalf("read type error fixture: %v", err)
	}

	_, err = session.Compile(string(source), "type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted invalid arguments and return types")
	}

	if !strings.Contains(err.Error(), "type error") || !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error = %v, want a type error mentioning string", err)
	}
}

func TestNew_descriptorExposesPageObjectSurface(t *testing.T) {
	module := webtestlua.New(webtestlua.Bindings{})

	if module.Name != "webtest" {
		t.Fatalf("module.Name = %q, want webtest", module.Name)
	}

	if module.Short == "" || module.Long == "" || module.Stub == "" || module.StubDoc == "" {
		t.Errorf("module docs/stub metadata not populated: %+v", module)
	}

	funcs := module.Functions()
	names := make([]string, len(funcs))

	for i, fn := range funcs {
		names[i] = fn.Name

		if fn.Doc == "" {
			t.Errorf("function %q has no doc", fn.Name)
		}

		if len(fn.Returns) != 2 {
			t.Errorf("%s returns = %v, want a (value, err) tuple", fn.Name, fn.Returns)
		}
	}

	wantFuncs := "page,visit,current_path,status,body,find,see,not_see,header,capabilities"
	if got := strings.Join(names, ","); got != wantFuncs {
		t.Fatalf("module functions = %s, want %s", got, wantFuncs)
	}

	records := module.Records()
	if len(records) != 2 || records[0].Name != "page" || records[1].Name != "element" {
		t.Fatalf("module records = %+v, want page and element", records)
	}

	pageFields := map[string]bool{}
	for _, field := range records[0].Fields {
		pageFields[field.Name] = true
	}

	for _, want := range []string{
		"path", "root", "visit", "component", "find", "fill", "submit",
		"submit_form", "see", "not_see", "current_path", "status", "body",
		"header", "wait_for", "click", "evaluate", "handle_dialog",
		"screenshot", "html", "dump",
	} {
		if !pageFields[want] {
			t.Errorf("page record missing field %q", want)
		}
	}

	elementFields := map[string]bool{}
	for _, field := range records[1].Fields {
		elementFields[field.Name] = true
	}

	for _, want := range []string{
		"exists", "does_not_exist", "count", "has_text", "has_exact_text",
		"has_class", "has_attribute", "has_attribute_value", "attr", "text",
		"find", "first", "nth", "wait_for", "click", "fill", "html",
	} {
		if !elementFields[want] {
			t.Errorf("element record missing field %q", want)
		}
	}
}
