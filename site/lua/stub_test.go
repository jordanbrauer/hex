package lua_test

import (
	"embed"
	"strings"
	"testing"

	gopherlua "github.com/yuin/gopher-lua"

	"github.com/jordanbrauer/hex/lua/teal"
	sitelua "github.com/jordanbrauer/hex/site/lua"
)

//go:embed testdata/*.tl
var sampleScripts embed.FS

// stub returns the generated Teal source from the site module descriptor.
func stub(t *testing.T) string {
	t.Helper()

	source := sitelua.New(sitelua.Bindings{}).Stub
	if source == "" {
		t.Fatal("site module descriptor carries no Teal stub")
	}

	return source
}

// newTealSession returns a Teal session with the generated site stub installed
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

	if err := session.AddTypeStub("site", stub(t)); err != nil {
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

	if err := teal.Check(L, stub(t), "site.d.tl"); err != nil {
		t.Fatalf("generated site stub is not valid Teal: %v", err)
	}
}

func TestTypeStub_metadataRecordsExposeRedirectFrom(t *testing.T) {
	// Both hook metadata records carry redirect_from as a string list; the
	// descriptor declaration and generated stub must stay in lockstep.
	if got := strings.Count(stub(t), "redirect_from: {string}"); got != 2 {
		t.Errorf("generated site stub declares redirect_from as {string} %d times, want 2 (frontmatter and page_meta)", got)
	}
}

func TestTypeStub_recordsMatchDecision14Contexts(t *testing.T) {
	// The records are the documented context shapes; the spliced fixtures below
	// type-check them. This guard keeps the decision-14 field names visible.
	for _, want := range []string{
		"local record page",
		"slug: string",
		"source_path: string",
		"section: page_section",
		"meta: page_meta",
		"flags: page_flags",
		"html: string | nil",
		"plaintext: string | nil",
		"toc: {toc_item} | nil",
		"local record site_context",
		"info: site_info",
		"entries: {entry_summary}",
	} {
		if !strings.Contains(stub(t), want) {
			t.Errorf("generated site stub is missing %q", want)
		}
	}
}

// stubWithFixture splices a fixture before the stub's final `return site`, so
// the fixture's type annotations are checked against the generated records in
// the same Teal file.
func stubWithFixture(t *testing.T, name string) string {
	t.Helper()

	source := stub(t)
	const tail = "\nreturn site\n"

	at := strings.LastIndex(source, tail)
	if at < 0 {
		t.Fatalf("generated site stub has no %q tail", strings.TrimSpace(tail))
	}

	return source[:at] + "\n" + readSample(t, name) + tail
}

func TestTypeStub_typechecksContextRecords(t *testing.T) {
	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	// The fixture builds a full page and site context and reads every
	// decision-14 field; a missing or wrongly typed record field fails here.
	fixture := stubWithFixture(t, "site_context_records.tl")

	if err := teal.Check(L, fixture, "site_context_records.tl"); err != nil {
		t.Fatalf("context records do not type-check against decision-14's shapes: %v", err)
	}
}

func TestTypeStub_rejectsMistypedContextField(t *testing.T) {
	L := gopherlua.NewState()
	t.Cleanup(L.Close)

	if err := teal.Load(L); err != nil {
		t.Fatalf("teal.Load: %v", err)
	}

	// page.meta.tags is an array of strings in the stub; reading it as a
	// plain string must be a compile error, so a record field drifting type
	// cannot slip through.
	fixture := stubWithFixture(t, "site_context_type_error.tl")

	err := teal.Check(L, fixture, "site_context_type_error.tl")
	if err == nil {
		t.Fatal("context field type error was accepted: page.meta.tags is not checked as {string}")
	}

	if !strings.Contains(err.Error(), "string") {
		t.Errorf("type error does not mention the expected type: %v", err)
	}
}

func TestTypeStub_typechecksSampleScript(t *testing.T) {
	session := newTealSession(t)

	if _, err := session.Compile(readSample(t, "site_sample.tl"), "site_sample.tl"); err != nil {
		t.Fatalf("Compile sample against the generated site stub: %v", err)
	}
}

func TestTypeStub_rejectsMistypedHookName(t *testing.T) {
	session := newTealSession(t)

	_, err := session.Compile(readSample(t, "site_type_error.tl"), "site_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a number where the stub declares site.filter's name argument as string")
	}

	if !strings.Contains(err.Error(), "string") {
		t.Errorf("Compile error does not mention the expected type: %v", err)
	}
}

func TestTypeStub_rejectsMistypedPriority(t *testing.T) {
	session := newTealSession(t)

	_, err := session.Compile(readSample(t, "site_priority_type_error.tl"), "site_priority_type_error.tl")
	if err == nil {
		t.Fatal("Compile accepted a string where the stub declares the priority argument as integer")
	}

	if !strings.Contains(err.Error(), "integer") {
		t.Errorf("Compile error does not mention the expected type: %v", err)
	}
}
