package theme_test

import (
	"html/template"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jordanbrauer/hex/wiki/theme"
)

func TestDefault_providesTemplatesAssetsAndTokens(t *testing.T) {
	th := theme.Default()

	if th.Name() != "default" {
		t.Errorf("Name() = %q, want default", th.Name())
	}

	for _, name := range []string{"index.html", "entry.html", "partials/header.html"} {
		if _, err := fs.Stat(th.Templates(), name); err != nil {
			t.Errorf("template %s missing: %v", name, err)
		}
	}

	if _, err := fs.Stat(th.Assets(), "chroma.css"); err != nil {
		t.Errorf("asset chroma.css missing: %v", err)
	}

	if th.Tokens().ColorBackground == "" || th.Tokens().MaxWidth == "" {
		t.Errorf("default tokens incomplete: %+v", th.Tokens())
	}
}

func TestTokens_cssRendersVariablesAndCustomKeys(t *testing.T) {
	tokens := theme.Tokens{
		ColorAccent: "#abc",
		MaxWidth:    "40rem",
		Custom:      map[string]string{"radius-lg": "12px", "a-key": "1"},
	}

	css := string(tokens.CSS())

	for _, want := range []string{
		"--wiki-color-accent:#abc;",
		"--wiki-max-width:40rem;",
		"--wiki-custom-radius-lg:12px;",
		"--wiki-custom-a-key:1;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS missing %q: %s", want, css)
		}
	}

	// Empty tokens are omitted.
	if strings.Contains(css, "--wiki-color-bg:") {
		t.Errorf("CSS rendered an unset token: %s", css)
	}
}

func TestOverlay_laterLayersWinFileByFileAndMergeTokens(t *testing.T) {
	base := theme.FromFS(
		fstest.MapFS{
			"page.html":   {Data: []byte("base page")},
			"shared.html": {Data: []byte("base shared")},
		},
		fstest.MapFS{
			"app.css": {Data: []byte("base css")},
		},
		theme.WithName("base"),
		theme.WithTokens(theme.Tokens{ColorAccent: "red", MaxWidth: "40rem"}),
		theme.WithFuncs(template.FuncMap{"a": func() string { return "base-a" }, "b": func() string { return "base-b" }}),
	)

	brand := theme.FromFS(
		fstest.MapFS{
			"page.html": {Data: []byte("brand page")},
		},
		fstest.MapFS{
			"app.css": {Data: []byte("brand css")},
		},
		theme.WithName("brand"),
		theme.WithTokens(theme.Tokens{ColorAccent: "blue", Custom: map[string]string{"x": "1"}}),
		theme.WithFuncs(template.FuncMap{"b": func() string { return "brand-b" }}),
	)

	merged := theme.Overlay(base, brand)

	if merged.Name() != "brand" {
		t.Errorf("Name() = %q, want brand (highest layer)", merged.Name())
	}

	read := func(fsys fs.FS, name string) string {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		return string(data)
	}

	if got := read(merged.Templates(), "page.html"); got != "brand page" {
		t.Errorf("page.html = %q, want the brand override", got)
	}

	if got := read(merged.Templates(), "shared.html"); got != "base shared" {
		t.Errorf("shared.html = %q, want the base fallback", got)
	}

	if got := read(merged.Assets(), "app.css"); got != "brand css" {
		t.Errorf("app.css = %q, want the brand override", got)
	}

	tokens := merged.Tokens()
	if tokens.ColorAccent != "blue" {
		t.Errorf("ColorAccent = %q, want brand blue", tokens.ColorAccent)
	}

	if tokens.MaxWidth != "40rem" {
		t.Errorf("MaxWidth = %q, want inherited base value", tokens.MaxWidth)
	}

	if tokens.Custom["x"] != "1" {
		t.Errorf("Custom = %v, want brand custom keys", tokens.Custom)
	}

	funcs := merged.Funcs()

	a, _ := funcs["a"].(func() string)
	b, _ := funcs["b"].(func() string)

	if a == nil || b == nil || a() != "base-a" || b() != "brand-b" {
		t.Errorf("funcs not merged by priority")
	}
}

func TestOverlay_readDirSeesAllLayers(t *testing.T) {
	base := theme.FromFS(fstest.MapFS{"one.html": {Data: []byte("1")}}, nil)
	top := theme.FromFS(fstest.MapFS{"two.html": {Data: []byte("2")}}, nil)

	entries, err := fs.ReadDir(theme.Overlay(base, top).Templates(), ".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	if len(entries) != 2 {
		t.Errorf("ReadDir = %d entries, want 2 (union of layers)", len(entries))
	}
}
