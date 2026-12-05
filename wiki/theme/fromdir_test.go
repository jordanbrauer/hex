package theme_test

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jordanbrauer/hex/wiki/theme"
)

// dirTheme builds a theme directory FS with the given theme.toml.
func dirTheme(t *testing.T, toml string) fstest.MapFS {
	t.Helper()

	m := fstest.MapFS{
		"templates/index.html":        {Data: []byte("custom index")},
		"templates/partials/nav.html": {Data: []byte("custom nav")},
		"assets/brand.css":            {Data: []byte("body{}")},
	}

	if toml != "" {
		m["theme.toml"] = &fstest.MapFile{Data: []byte(toml)}
	}

	return m
}

func TestFromDirectory_readsTokensAndName(t *testing.T) {
	fsys := dirTheme(t, `
[theme]
name = "brand"

[tokens]
color-accent = "#ff0066"
color-bg = "#101010"
font-sans = "Inter, sans-serif"
radius-lg = "16px"
`)

	th, err := theme.FromDirectory(fsys)
	if err != nil {
		t.Fatalf("FromDirectory: %v", err)
	}

	if th.Name() != "brand" {
		t.Errorf("Name() = %q, want brand", th.Name())
	}

	tokens := th.Tokens()

	if tokens.ColorAccent != "#ff0066" || tokens.ColorBackground != "#101010" {
		t.Errorf("colour tokens = %+v", tokens)
	}

	if tokens.FontSans != "Inter, sans-serif" {
		t.Errorf("FontSans = %q", tokens.FontSans)
	}

	if tokens.Custom["radius-lg"] != "16px" {
		t.Errorf("Custom = %v, want radius-lg passthrough", tokens.Custom)
	}

	// Tokens.CSS must surface both mapped and custom values.
	css := string(tokens.CSS())
	for _, want := range []string{"--wiki-color-accent:#ff0066;", "--wiki-custom-radius-lg:16px;"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS missing %q: %s", want, css)
		}
	}
}

func TestFromDirectory_composesWithOverlay(t *testing.T) {
	base := theme.FromFS(
		fstest.MapFS{"index.html": {Data: []byte("base index")}, "entry.html": {Data: []byte("base entry")}},
		nil,
		theme.WithName("base"),
		theme.WithTokens(theme.Tokens{ColorText: "#111"}),
	)

	brand, err := theme.FromDirectory(dirTheme(t, ""))
	if err != nil {
		t.Fatalf("FromDirectory: %v", err)
	}

	merged := theme.Overlay(base, brand)

	// Brand templates win…
	data, err := fs.ReadFile(merged.Templates(), "index.html")
	if err != nil {
		t.Fatalf("read index: %v", err)
	}

	if string(data) != "custom index" {
		t.Errorf("index.html = %q, want the brand override", data)
	}

	// …while the base's pages remain available.
	if _, err := fs.Stat(merged.Templates(), "entry.html"); err != nil {
		t.Errorf("base entry.html lost in overlay: %v", err)
	}

	// Base tokens survive where the brand is silent.
	if merged.Tokens().ColorText == "" {
		t.Error("base ColorText lost in overlay")
	}
}

func TestFromDirectory_requiresTemplatesDir(t *testing.T) {
	fsys := fstest.MapFS{"theme.toml": {Data: []byte("[theme]\nname = \"x\"\n")}}

	if _, err := theme.FromDirectory(fsys); err == nil {
		t.Error("FromDirectory without templates/ = nil error, want rejection")
	}
}

func TestFromDirectory_withoutThemeTomlStillWorks(t *testing.T) {
	th, err := theme.FromDirectory(dirTheme(t, ""))
	if err != nil {
		t.Fatalf("FromDirectory: %v", err)
	}

	if th.Name() != "custom" {
		t.Errorf("Name() = %q, want the custom default", th.Name())
	}
}
