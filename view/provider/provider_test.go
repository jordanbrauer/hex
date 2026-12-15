package provider_test

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
	"github.com/jordanbrauer/hex/view/provider"
	"github.com/jordanbrauer/hex/web"
)

//go:embed testdata
var testdataFS embed.FS

// newKernel binds an unstarted *web.Server as "http", the only dependency
// view/provider has besides the optional "assets" set.
func newKernel(t *testing.T) *hex.App {
	t.Helper()

	kernel := hex.New()

	kernel.Singleton("http", func(*container.Container) (any, error) {
		return web.New(web.Options{}), nil
	})

	return kernel
}

func sub(t *testing.T, dir string) fs.FS {
	t.Helper()

	s, err := fs.Sub(testdataFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("sub testdata/%s: %v", dir, err)
	}

	return s
}

func bindAssets(t *testing.T, kernel *hex.App) *asset.Assets {
	t.Helper()

	assets, err := asset.New(asset.Options{Source: asset.FromFS(sub(t, "dist"))})
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	kernel.Singleton("assets", func(*container.Container) (any, error) {
		return assets, nil
	})

	return assets
}

func render(t *testing.T, kernel *hex.App, name string, data any) string {
	t.Helper()

	engine, err := container.Make[*view.Engine](kernel, "view")
	if err != nil {
		t.Fatalf("Make(view): %v", err)
	}

	var buf bytes.Buffer
	if err := engine.Render(nil, &buf, name, data); err != nil {
		t.Fatalf("Render(%q): %v", name, err)
	}

	return buf.String()
}

func TestProvider_injectsAssetFuncFromTheAssetsBinding(t *testing.T) {
	kernel := newKernel(t)
	assets := bindAssets(t, kernel)

	p := &provider.Provider{FS: sub(t, "asset")}
	if err := p.Register(kernel); err != nil {
		t.Fatalf("register view provider: %v", err)
	}

	out := render(t, kernel, "asset", nil)

	if want := `<link rel="stylesheet" href="` + assets.URL("css/app.css") + `">`; !strings.Contains(out, want) {
		t.Errorf("output = %q, want it to contain %q", out, want)
	}
}

func TestProvider_assetFuncSurvivesConsumerFuncs(t *testing.T) {
	kernel := newKernel(t)
	bindAssets(t, kernel)

	p := &provider.Provider{
		FS: sub(t, "merged"),
		Options: []view.Option{
			view.WithFuncs(template.FuncMap{"upper": strings.ToUpper}),
		},
	}
	if err := p.Register(kernel); err != nil {
		t.Fatalf("register view provider: %v", err)
	}

	out := render(t, kernel, "merged", map[string]any{"Message": "home"})

	for _, want := range []string{`href="/assets/css/app.css"`, ">HOME</a>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output = %q, want it to contain %q", out, want)
		}
	}
}

func TestProvider_consumerFuncOverridesTheInjectedAssetFunc(t *testing.T) {
	kernel := newKernel(t)
	bindAssets(t, kernel)

	p := &provider.Provider{
		FS: sub(t, "asset"),
		Options: []view.Option{
			view.WithFuncs(template.FuncMap{
				"asset": func(name string) string { return "/custom/" + name },
			}),
		},
	}
	if err := p.Register(kernel); err != nil {
		t.Fatalf("register view provider: %v", err)
	}

	out := render(t, kernel, "asset", nil)

	if want := `href="/custom/css/app.css"`; !strings.Contains(out, want) {
		t.Errorf("output = %q, want the consumer func's %q", out, want)
	}
}

func TestProvider_withoutAssetsBindingRendersPlainTemplates(t *testing.T) {
	kernel := newKernel(t)

	p := &provider.Provider{FS: sub(t, "plain")}
	if err := p.Register(kernel); err != nil {
		t.Fatalf("register view provider without assets: %v", err)
	}

	if out := render(t, kernel, "plain", map[string]any{"Message": "home"}); !strings.Contains(out, "<p>home</p>") {
		t.Errorf("output = %q, want the plain page", out)
	}
}

func TestProvider_withoutAssetsBindingLeavesAssetUndefined(t *testing.T) {
	kernel := newKernel(t)

	err := (&provider.Provider{FS: sub(t, "asset")}).Register(kernel)
	if err == nil {
		t.Fatal("Register succeeded, want the undefined asset func to fail template parsing")
	}

	if !strings.Contains(err.Error(), `function "asset" not defined`) {
		t.Errorf("error = %q, want it to name the undefined asset func", err)
	}
}

func TestProvider_loadsScopedTemplateScriptsBeforeParsing(t *testing.T) {
	kernel := newKernel(t)

	if err := (&provider.Provider{FS: sub(t, "scripts")}).Register(kernel); err != nil {
		t.Fatalf("register view provider: %v", err)
	}

	if out := render(t, kernel, "root", nil); !strings.Contains(out, "hello:go|teal:tl|fennel:fnl|RootBrand") {
		t.Errorf("root output = %q, want root script funcs and data across .lua/.tl/.fnl", out)
	}

	if out := render(t, kernel, "pages/page", nil); !strings.Contains(out, "hello:go|page:x|teal:p|PagesBrand") {
		t.Errorf("pages/page output = %q, want inherited root funcs and child scope data", out)
	}
}

func TestProvider_sharesScriptFuncsAcrossGotmplMarkdownAndPug(t *testing.T) {
	kernel := newKernel(t)

	p := &provider.Provider{
		FS: sub(t, "scripts"),
		Options: []view.Option{
			view.WithExtension(".gotmpl"),
			view.WithPreprocessor(".pug", jade.Preprocess),
			view.WithMarkdownTemplates(),
		},
	}
	if err := p.Register(kernel); err != nil {
		t.Fatalf("register view provider: %v", err)
	}

	for name, want := range map[string][]string{
		"root":          {"hello:go", "teal:tl", "fennel:fnl", "RootBrand"},
		"pages/page":    {"hello:go", "page:x", "teal:p", "PagesBrand"},
		"markdown/page": {"hello:markdown", "teal:m", "fennel:m", "HandlerBrand"},
		"pug/page":      {"pug:world", "<p>3</p>"},
	} {
		var data any
		if name == "markdown/page" {
			data = map[string]any{"brand": "HandlerBrand", "Word": "markdown"}
		}

		out := render(t, kernel, name, data)
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s output = %q, want %q", name, out, w)
			}
		}
	}
}

func TestProvider_reportsTemplateScriptErrorsWithTheirPath(t *testing.T) {
	kernel := newKernel(t)

	err := (&provider.Provider{FS: sub(t, "badscripts")}).Register(kernel)
	if err == nil || !strings.Contains(err.Error(), "broken.lua") {
		t.Fatalf("Register with a broken template script = %v, want an error naming broken.lua", err)
	}
}

func TestProvider_loadsScriptsRelativeToTheScanDir(t *testing.T) {
	kernel := newKernel(t)

	p := &provider.Provider{FS: sub(t, "dirscripts"), Dir: "views"}
	if err := p.Register(kernel); err != nil {
		t.Fatalf("register view provider with Dir: %v", err)
	}

	if out := render(t, kernel, "pages/home", nil); !strings.Contains(out, "dir:scan|DirBrand") {
		t.Errorf("Dir scan output = %q, want scripts resolved relative to the scan root", out)
	}
}
