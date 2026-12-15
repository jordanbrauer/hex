package view_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
)

func renderEngine(t *testing.T, engine *view.Engine, name string, data any) string {
	t.Helper()

	var buf bytes.Buffer
	if err := engine.Render(nil, &buf, name, data); err != nil {
		t.Fatalf("Render(%q): %v", name, err)
	}

	return buf.String()
}

func TestEngine_loadsMarkdownAlongsideGotmplAndPug(t *testing.T) {
	engine, err := view.New(subFS(t, testFS, "testdata/mixed"),
		view.WithExtension(".gotmpl"),
		view.WithPreprocessor(".pug", jade.Preprocess),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	names := engine.Names()
	for _, want := range []string{"pages/home", "pages/article", "pages/card"} {
		if !strings.Contains(names, want) {
			t.Errorf("Names() = %q, want %q", names, want)
		}
	}

	if got := renderEngine(t, engine, "pages/home", map[string]any{"Heading": "Home", "Name": "hex"}); !strings.Contains(got, "<h1>Home</h1>") {
		t.Errorf("gotmpl page = %q", got)
	}

	if got := renderEngine(t, engine, "pages/card", map[string]any{"Message": "pug works"}); !strings.Contains(got, "pug works") {
		t.Errorf("pug page = %q", got)
	}

	md := renderEngine(t, engine, "pages/article", map[string]any{"NotAnAction": "REPLACED"})

	for _, want := range []string{
		`<h1 id="mixed-article">Mixed Article</h1>`,
		"Content by default: {{ .NotAnAction }} stays literal, even in prose.",
		"{{ .AlsoLiteral }}",
		"{{ .StillLiteral }}",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown page missing %q:\n%s", want, md)
		}
	}

	if strings.Contains(md, "REPLACED") {
		t.Errorf("default markdown page evaluated template data:\n%s", md)
	}

	if strings.Contains(md, "title: Mixed Article") || strings.Contains(md, "tags: [docs, sample]") {
		t.Errorf("frontmatter leaked into markdown output:\n%s", md)
	}
}

func TestEngine_markdownTemplatesOptInEvaluatesActions(t *testing.T) {
	engine, err := view.New(subFS(t, testFS, "testdata/templated"), view.WithMarkdownTemplates())
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := renderEngine(t, engine, "page", map[string]any{
		"Heading": "Welcome",
		"Name":    "World",
	})

	for _, want := range []string{"Welcome", "Hello, <strong>World</strong>"} {
		if !strings.Contains(out, want) {
			t.Errorf("opted-in markdown output missing %q:\n%s", want, out)
		}
	}

	if strings.Contains(out, "Ignored By Render Data") {
		t.Errorf("frontmatter leaked into output:\n%s", out)
	}

	if strings.Contains(out, "{{ .Heading }}") {
		t.Errorf("opt-in action was not evaluated:\n%s", out)
	}
}

func TestEngine_markdownWithoutOptInKeepsTemplateSyntaxLiteral(t *testing.T) {
	engine, err := view.New(subFS(t, testFS, "testdata/templated"))
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	out := renderEngine(t, engine, "page", map[string]any{
		"Heading": "Welcome",
		"Name":    "World",
	})

	for _, want := range []string{"{{ .Heading }}", "{{ .Name }}"} {
		if !strings.Contains(out, want) {
			t.Errorf("literal markdown output missing %q:\n%s", want, out)
		}
	}

	if strings.Contains(out, "Welcome") || strings.Contains(out, "<strong>World</strong>") {
		t.Errorf("default markdown page evaluated template actions:\n%s", out)
	}
}

func TestEngine_markdownFrontmatterIsStrict(t *testing.T) {
	for _, dir := range []string{"unterminated", "invalid-yaml", "non-mapping"} {
		t.Run(dir, func(t *testing.T) {
			_, err := view.New(subFS(t, badFS, "testdata-bad/"+dir))
			if err == nil {
				t.Fatal("view.New = nil error, want frontmatter error")
			}

			if !strings.Contains(err.Error(), "broken.md") {
				t.Errorf("error = %v, want it to name broken.md", err)
			}
		})
	}
}

func TestEngine_markdownBlocksRawHTMLUnlessConfigured(t *testing.T) {
	engine, err := view.New(subFS(t, testFS, "testdata/unsafe"))
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	got := renderEngine(t, engine, "page", nil)
	if strings.Contains(got, `<span class="raw">`) || !strings.Contains(got, "raw HTML omitted") {
		t.Errorf("default markdown output passed raw HTML through:\n%s", got)
	}

	md := view.DefaultMarkdown()
	md.Unsafe = true

	unsafeEngine, err := view.New(subFS(t, testFS, "testdata/unsafe"), view.WithMarkdown(md))
	if err != nil {
		t.Fatalf("view.New WithMarkdown: %v", err)
	}

	got = renderEngine(t, unsafeEngine, "page", nil)
	if !strings.Contains(got, `<span class="raw">`) {
		t.Errorf("opted-in Unsafe markdown output blocked raw HTML:\n%s", got)
	}
}
