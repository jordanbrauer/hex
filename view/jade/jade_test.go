package jade_test

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
)

//go:embed testdata
var testFS embed.FS

func sub(t *testing.T, dir ...string) fs.FS {
	t.Helper()

	path := "testdata"
	for _, part := range dir {
		path += "/" + part
	}

	sub, err := fs.Sub(testFS, path)
	if err != nil {
		t.Fatalf("sub %s: %v", path, err)
	}

	return sub
}

func render(t *testing.T, engine *view.Engine, name string, data any) string {
	t.Helper()

	var buf bytes.Buffer

	if err := engine.Render(nil, &buf, name, data); err != nil {
		t.Fatalf("Render(%q): %v", name, err)
	}

	return buf.String()
}

func TestPreprocess_producesHTMLTemplateSource(t *testing.T) {
	source := []byte(`
p= Message
`)

	out, err := jade.Preprocess("t.jade", source)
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
		view.WithPreprocessor(".jade", jade.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := render(t, engine, "pages/home", map[string]any{
		"Title":   "Test",
		"Heading": "Hello, Jade",
	})

	for _, want := range []string{
		"<!DOCTYPE html>",
		"<title>Test</title>",
		"<h1>Hello, Jade</h1>",
		"Welcome to the Jade-rendered page.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("home output missing %q:\n%s", want, out)
		}
	}
}

func TestEngine_mixesJadeAndGotmpl(t *testing.T) {
	// Verify that both preprocessors coexist. The default .gotmpl
	// still works when we opt into .jade.
	engine, err := view.New(sub(t),
		view.WithExtension(".gotmpl"),
		view.WithPreprocessor(".jade", jade.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := render(t, engine, "pages/home", map[string]any{
		"Title":   "T",
		"Heading": "H",
	})

	if !strings.Contains(out, "<h1>H</h1>") {
		t.Errorf("jade output = %q, want the rendered heading", out)
	}

	plain := render(t, engine, "pages/plain", map[string]any{"Message": "plain works"})
	if !strings.Contains(plain, "<p>plain works</p>") {
		t.Errorf("gotmpl output = %q, want the plain template", plain)
	}
}

func TestNew_compilesIncludesAndExtendsThroughFS(t *testing.T) {
	fsys := sub(t, "fs")
	compiler := jade.New(fsys)

	engine, err := view.New(fsys,
		view.WithPreprocessor(".pug", compiler.Preprocess),
		view.WithPreprocessor(".jade", compiler.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := render(t, engine, "pages/full", map[string]any{
		"Title":       "FS-aware",
		"LayoutLabel": "From layout",
		"Widget":      "From widget",
		"Heading":     "From page",
		"AliasText":   "From .jade include",
	})

	for _, want := range []string{
		"<!DOCTYPE html>",
		"<title>FS-aware</title>",
		`<header class="layout">From layout</header>`,
		"<h1>From page</h1>",
		`<span class="jade-alias">From .jade include</span>`,
		`<p class="widget">From widget</p>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("pages/full output missing %q:\n%s", want, out)
		}
	}
}

func TestEngine_rendersLoopsThroughFSCompiler(t *testing.T) {
	fsys := sub(t, "fs")
	compiler := jade.New(fsys)

	engine, err := view.New(fsys,
		view.WithPreprocessor(".pug", compiler.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := render(t, engine, "pages/loop", map[string]any{
		"Items": []string{"alpha", "beta"},
	})

	for _, want := range []string{
		`<ul class="items">`,
		`<li data-index="0">alpha</li>`,
		`<li data-index="1">beta</li>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("pages/loop output missing %q:\n%s", want, out)
		}
	}
}

func TestEngine_rendersHTMXAlpineTailwindAttributes(t *testing.T) {
	fsys := sub(t, "attrs")
	compiler := jade.New(fsys)

	engine, err := view.New(fsys,
		view.WithPreprocessor(".pug", compiler.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := render(t, engine, "interop", map[string]any{
		"URL":   "/items/1",
		"Class": "link",
	})

	got := elementAttributes(t, out)
	want := map[string]map[string]string{
		"htmx": {
			"id":                   "htmx",
			"hx-get":               "/contacts",
			"hx-post":              "/contacts",
			"hx-target":            "#result",
			"hx-swap":              "outerHTML settle:50ms",
			"hx-trigger":           "every 2s [document.visibilityState === 'visible']",
			"hx-vals":              `{"page": 1, "tags": ["a", "b"]}`,
			"hx-on::after-request": "if (event.detail.successful) { console.log('saved') }",
		},
		"alpine": {
			"id":                  "alpine",
			"x-data":              "{ open: false, count: 0 }",
			"@click.stop.prevent": "count += 1",
			":class":              "open ? 'is-open' : 'is-closed'",
			"x-on:custom-event":   "count = $event.detail.count",
			"x-cloak":             "x-cloak",
		},
		"tailwind": {
			"id":    "tailwind",
			"class": "hover:bg-red-500 sm:p-4 group-data-[state=open]:block bg-[url('/img/hero.png')] w-[calc(100%-2rem)] after:content-['*']",
		},
		"expression": {
			"id":    "expression",
			"href":  "/items/1",
			"class": "link",
		},
	}

	for id, wantAttrs := range want {
		attrs, ok := got[id]
		if !ok {
			t.Errorf("element #%s missing from rendered HTML:\n%s", id, out)
			continue
		}

		for name, wantVal := range wantAttrs {
			if gotVal, ok := attrs[name]; !ok || gotVal != wantVal {
				t.Errorf("#%s %s = %q (present %v), want %q", id, name, gotVal, ok, wantVal)
			}
		}
	}
}

func TestMergeFuncs_mergesRuntimeFuncsWithCallerLayers(t *testing.T) {
	runtime := jade.RuntimeFuncMap()
	if runtime == nil {
		t.Fatal("RuntimeFuncMap() = nil, want a non-nil FuncMap")
	}

	for _, name := range []string{"safeHTML", "add", "ternary", "list", "spreadAttrs"} {
		if _, ok := runtime[name]; !ok {
			t.Errorf("RuntimeFuncMap() missing %q", name)
		}
	}

	merged := jade.MergeFuncs(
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

func TestEngine_runtimeFuncsSupportPugExpressions(t *testing.T) {
	fsys := sub(t, "runtime")
	compiler := jade.New(fsys)

	engine, err := view.New(fsys,
		view.WithPreprocessor(".pug", compiler.Preprocess),
		view.WithFuncs(jade.RuntimeFuncMap()),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := render(t, engine, "page", map[string]any{"Trusted": "<strong>safe</strong>"})

	for _, want := range []string{"<p>3</p>", "<strong>safe</strong>"} {
		if !strings.Contains(out, want) {
			t.Errorf("runtime helper output missing %q: %q", want, out)
		}
	}
}

func elementAttributes(t *testing.T, source string) map[string]map[string]string {
	t.Helper()

	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatalf("parse rendered HTML: %v", err)
	}

	out := map[string]map[string]string{}

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			attrs := map[string]string{}
			for _, attr := range n.Attr {
				attrs[attr.Key] = attr.Val
			}

			if id := attrs["id"]; id != "" {
				out[id] = attrs
			}
		}

		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(doc)

	return out
}
