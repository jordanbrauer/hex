package jade_test

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/view"
	viewjade "github.com/jordanbrauer/hex/view/jade"
)

//go:embed testdata
var testFS embed.FS

func sub(t *testing.T) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testFS, "testdata")
	if err != nil {
		t.Fatalf("sub: %v", err)
	}

	return sub
}

func TestPreprocess_producesHTMLTemplateSource(t *testing.T) {
	source := []byte(`
p= .Message
`)

	out, err := viewjade.Preprocess("t.jade", source)
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}

	if !strings.Contains(out, "<p>") {
		t.Errorf("expected <p> tag in output:\n%s", out)
	}

	if !strings.Contains(out, ".Message") {
		t.Errorf("expected .Message expression in output:\n%s", out)
	}
}

func TestEngine_rendersJadeTemplate(t *testing.T) {
	engine, err := view.New(sub(t),
		view.WithPreprocessor(".jade", viewjade.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	var buf bytes.Buffer

	err = engine.Render(nil, &buf, "pages/home", map[string]any{
		"Title":   "Test",
		"Heading": "Hello, Jade",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "<!DOCTYPE html>") {
		t.Errorf("missing doctype: %s", out)
	}

	if !strings.Contains(out, "<title>Test</title>") {
		t.Errorf("title not injected: %s", out)
	}

	if !strings.Contains(out, "<h1>Hello, Jade</h1>") {
		t.Errorf("heading not injected: %s", out)
	}

	if !strings.Contains(out, "Welcome") {
		t.Errorf("body text missing: %s", out)
	}
}

func TestEngine_mixesJadeAndGotmpl(t *testing.T) {
	// Verify that both preprocessors coexist. The default .gotmpl
	// still works when we opt into .jade.
	engine, err := view.New(sub(t),
		view.WithExtension(".gotmpl"),
		view.WithPreprocessor(".jade", viewjade.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	// If the engine loaded both, calling Render on the jade one works.
	var buf bytes.Buffer
	err = engine.Render(nil, &buf, "pages/home", map[string]any{
		"Title":   "T",
		"Heading": "H",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
}

func TestMergeFuncs_mergesRuntimeFuncsWithCallerLayers(t *testing.T) {
	runtime := viewjade.RuntimeFuncMap()
	if runtime == nil {
		t.Fatal("RuntimeFuncMap() = nil, want a non-nil FuncMap")
	}

	merged := viewjade.MergeFuncs(
		template.FuncMap{"label": func() string { return "app" }, "upper": strings.ToUpper},
		template.FuncMap{"label": func() string { return "theme" }},
	)

	label, ok := merged["label"].(func() string)
	if !ok || label() != "theme" {
		t.Errorf("merged label = %#v, want the later layer to win", merged["label"])
	}

	upper, ok := merged["upper"].(func(string) string)
	if !ok || upper("go") != "GO" {
		t.Errorf("merged upper = %#v, want earlier layer func preserved", merged["upper"])
	}

	if _, leaked := runtime["label"]; leaked {
		t.Error("MergeFuncs mutated RuntimeFuncMap with a caller func")
	}
}
