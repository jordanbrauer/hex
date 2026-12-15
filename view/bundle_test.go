package view_test

import (
	"bytes"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
)

type pageRoot struct {
	Title string
}

func rootType() func(any) string {
	return func(v any) string {
		switch v.(type) {
		case map[string]any:
			return "map"
		case pageRoot:
			return "struct"
		default:
			return "other"
		}
	}
}

func bundleFS(t *testing.T) fs.FS {
	t.Helper()

	return subFS(t, testFS, "testdata/bundle")
}

func TestNewBundle_buildsExtensionsPreprocessorsFuncsAndAssetInjection(t *testing.T) {
	engine, err := view.NewBundle(view.Bundle{
		Templates:  bundleFS(t),
		Extensions: []string{".html"},
		Preprocessors: map[string]view.Preprocessor{
			".pug": jade.Preprocess,
		},
		Funcs: template.FuncMap{
			"upper":    strings.ToUpper,
			"rootType": rootType(),
		},
		Asset: func(name string) string { return "/static/" + strings.TrimPrefix(name, "/") },
	})
	if err != nil {
		t.Fatalf("NewBundle: %v", err)
	}

	var out bytes.Buffer
	if err := engine.Render(nil, &out, "page", map[string]any{"Title": "home"}); err != nil {
		t.Fatalf("Render page: %v", err)
	}

	got := out.String()
	for _, want := range []string{"HOME|map|", `href="/static/css/app.css"`, "<p>home</p>"} {
		if !strings.Contains(got, want) {
			t.Errorf("page output %q missing %q", got, want)
		}
	}

	out.Reset()

	if err := engine.Render(nil, &out, "card", map[string]any{"Title": "pug card"}); err != nil {
		t.Fatalf("Render card: %v", err)
	}

	if !strings.Contains(out.String(), "pug card") {
		t.Errorf("pug output = %q, want the card title", out.String())
	}

	if engine.Lookup("page") == nil {
		t.Error("Lookup(page) = nil, want the parsed template")
	}

	out.Reset()

	if err := engine.Partial(&out, "partial", map[string]any{"Title": "fragment"}); err != nil {
		t.Fatalf("Partial: %v", err)
	}

	if strings.TrimSpace(out.String()) != "<p>fragment</p>" {
		t.Errorf("Partial output = %q, want only the defined block", out.String())
	}
}

func TestNewBundle_keepsStructRootsSupportedWithoutConversion(t *testing.T) {
	engine, err := view.NewBundle(view.Bundle{
		Templates:  bundleFS(t),
		Extensions: []string{".html"},
		Funcs: template.FuncMap{
			"upper":    strings.ToUpper,
			"rootType": rootType(),
		},
		Asset: func(string) string { return "" },
	})
	if err != nil {
		t.Fatalf("NewBundle: %v", err)
	}

	var out bytes.Buffer
	if err := engine.Render(nil, &out, "page", pageRoot{Title: "typed"}); err != nil {
		t.Fatalf("Render struct root: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "TYPED|struct|") {
		t.Errorf("struct-root output = %q, want the struct passed through without map conversion", got)
	}
}

func TestNewBundle_precedenceFuncsOverAssetAndOptionsLast(t *testing.T) {
	base := func(asset func(string) string, funcs template.FuncMap, opts ...view.Option) (*view.Engine, error) {
		merged := template.FuncMap{"upper": strings.ToUpper, "rootType": rootType()}
		for k, v := range funcs {
			merged[k] = v
		}

		return view.NewBundle(view.Bundle{
			Templates:  bundleFS(t),
			Extensions: []string{".html"},
			Asset:      asset,
			Funcs:      merged,
			Options:    opts,
		})
	}

	engine, err := base(
		func(string) string { return "/asset/" },
		template.FuncMap{"asset": func(string) string { return "/func/" }},
	)
	if err != nil {
		t.Fatalf("NewBundle: %v", err)
	}

	var out bytes.Buffer

	if err := engine.Render(nil, &out, "page", map[string]any{"Title": "x"}); err != nil {
		t.Fatalf("Render: %v", err)
	}

	if !strings.Contains(out.String(), `href="/func/"`) {
		t.Errorf("Bundle.Funcs did not override Bundle.Asset: %q", out.String())
	}

	engine, err = base(
		func(string) string { return "/asset/" },
		template.FuncMap{"asset": func(string) string { return "/func/" }},
		view.WithFuncs(template.FuncMap{"asset": func(string) string { return "/option/" }}),
	)
	if err != nil {
		t.Fatalf("NewBundle with option: %v", err)
	}

	out.Reset()

	if err := engine.Render(nil, &out, "page", map[string]any{"Title": "x"}); err != nil {
		t.Fatalf("Render with option: %v", err)
	}

	if !strings.Contains(out.String(), `href="/option/"`) {
		t.Errorf("Bundle.Options did not win over Funcs and Asset: %q", out.String())
	}
}
