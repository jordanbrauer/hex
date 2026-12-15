package lua_test

import (
	"bytes"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
	"github.com/jordanbrauer/hex/view/lua"
)

//go:embed testdata
var testFS embed.FS

func subFS(t *testing.T, dir string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(testFS, "testdata/"+dir)
	if err != nil {
		t.Fatalf("fs.Sub(%q): %v", dir, err)
	}

	return sub
}

func loadFS(t *testing.T, dir string) (*lua.Loader, fs.FS) {
	t.Helper()

	fsys := subFS(t, dir)

	loader, err := lua.Load(fsys)
	if err != nil {
		t.Fatalf("lua.Load(%q): %v", dir, err)
	}

	t.Cleanup(func() { _ = loader.Close() })

	return loader, fsys
}

func bundleEngine(t *testing.T, fsys fs.FS, loader *lua.Loader, preprocessors map[string]view.Preprocessor) *view.Engine {
	t.Helper()

	engine, err := view.NewBundle(view.Bundle{
		Templates:     fsys,
		Preprocessors: preprocessors,
		Scopes:        loader.Scopes(),
	})
	if err != nil {
		t.Fatalf("view.NewBundle: %v", err)
	}

	return engine
}

func render(t *testing.T, engine *view.Engine, name string, data any) string {
	t.Helper()

	var out bytes.Buffer
	if err := engine.Render(nil, &out, name, data); err != nil {
		t.Fatalf("Render(%q): %v", name, err)
	}

	return out.String()
}

func TestLoad_discoversArbitraryLuaTealFennelAndRendersGoTemplates(t *testing.T) {
	loader, fsys := loadFS(t, "project")
	engine := bundleEngine(t, fsys, loader, nil)

	out := render(t, engine, "home", map[string]any{"Name": "Ada"})
	want := "Hello, Ada! (Acme)|HELLO, ADA! (ACME)|teal:t|fennel:f|Acme|2|Acme tools"
	if !strings.Contains(out, want) {
		t.Errorf("home output = %q, want to contain %q", out, want)
	}

	// Standard libraries and compiler internal globals are never exported as data.
	stdOut := render(t, engine, "stdlib", nil)
	if !strings.Contains(stdOut, "OK|") {
		t.Errorf("stdlib output = %q, want safe() result", stdOut)
	}

	if strings.Contains(stdOut, "LEAK") {
		t.Errorf("stdlib/internal global leaked into template data: %q", stdOut)
	}
}

func TestLoad_sameDirectoryScriptsShareEnvironmentAndInheritScopes(t *testing.T) {
	loader, fsys := loadFS(t, "project")
	engine := bundleEngine(t, fsys, loader, nil)

	child := render(t, engine, "pages/child", map[string]any{"Name": "Ada"})
	wantChild := "Hello, Ada! (Acme)|child-shout:x|child:Ada|Pages Brand|2|child:Ada &lt;- Hello, Ada! (Acme) / Acme tools|Hello, Load! (Acme)"
	if !strings.Contains(child, wantChild) {
		t.Errorf("pages/child output = %q, want to contain %q", child, wantChild)
	}

	override := map[string]any{"Name": "Ada", "brand": "Handler"}
	overridden := render(t, engine, "pages/child", override)
	if !strings.Contains(overridden, "|Handler|2") {
		t.Errorf("handler data did not override script default: %q", overridden)
	}

	if strings.Contains(overridden, "Pages Brand") {
		t.Errorf("script default overrode handler data: %q", overridden)
	}

	if override["brand"] != "Handler" || len(override) != 2 {
		t.Errorf("Render mutated caller data map: %#v", override)
	}

	// Parent functions keep their defining scope even when a child shadows the
	// parent's data name.
	admin := render(t, engine, "admin/page", nil)
	wantAdmin := "admin-only|Hello, Ada! (Acme)|Admin"
	if !strings.Contains(admin, wantAdmin) {
		t.Errorf("admin/page output = %q, want to contain %q", admin, wantAdmin)
	}
}

func TestLoad_siblingScopesStayIsolated(t *testing.T) {
	loader, fsys := loadFS(t, "isolation")
	engine := bundleEngine(t, fsys, loader, nil)

	alpha := render(t, engine, "alpha/page", nil)
	if !strings.Contains(alpha, "alpha|alpha|alpha-only") {
		t.Errorf("alpha/page output = %q, want alpha scope", alpha)
	}

	beta := render(t, engine, "beta/page", nil)
	if !strings.Contains(beta, "beta|beta|clean") {
		t.Errorf("beta/page output = %q, want isolated beta scope", beta)
	}
}

func TestLoad_duplicateGlobalsNameBothScripts(t *testing.T) {
	cases := []struct {
		name string
		dir  string
		key  string
	}{
		{"function", "duplicates", "repeatName"},
		{"data", "duplicates-data", "brand"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loader, err := lua.Load(subFS(t, tc.dir))
			if loader != nil {
				_ = loader.Close()
			}

			if err == nil {
				t.Fatalf("lua.Load(%q) succeeded; want duplicate error", tc.dir)
			}

			for _, want := range []string{tc.key, "a.lua", "b.lua"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("duplicate error = %q, want to mention %q", err, want)
				}
			}
		})
	}
}

func TestLoad_localDefinitionsStayPrivate(t *testing.T) {
	loader, fsys := loadFS(t, "privacy")
	engine := bundleEngine(t, fsys, loader, nil)

	out := render(t, engine, "page", nil)
	want := "hidden-fn|Public|clean|clean"
	if !strings.Contains(out, want) {
		t.Errorf("privacy page output = %q, want %q", out, want)
	}

	// A local function must not reach the template FuncMap.
	localLoader, localFS := loadFS(t, "localcall")

	if _, err := view.NewBundle(view.Bundle{
		Templates: localFS,
		Scopes:    localLoader.Scopes(),
	}); err == nil {
		t.Fatal("NewBundle succeeded; local function leaked into template funcs")
	} else if !strings.Contains(err.Error(), "hidden") {
		t.Errorf("template parse error = %q, want local function name", err)
	}
}

func TestLoad_scriptsLoadOnceBeforeTemplatesAreParsed(t *testing.T) {
	loader, fsys := loadFS(t, "loadonce")
	engine := bundleEngine(t, fsys, loader, nil)

	for i := range 3 {
		out := strings.TrimSpace(render(t, engine, "page", nil))
		if out != "1" {
			t.Errorf("render %d output = %q, want 1 (script must load only once)", i+1, out)
		}
	}
}

func TestLoad_errorsIdentifyScriptPath(t *testing.T) {
	cases := []struct {
		name string
		dir  string
		want []string
	}{
		{"lua syntax", "errors/syntax", []string{"broken.lua"}},
		{"teal compile", "errors/teal", []string{"broken.tl"}},
		{"fennel compile", "errors/fennel", []string{"broken.fnl"}},
		{"runtime", "errors/runtime", []string{"broken.lua", "boom"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loader, err := lua.Load(subFS(t, tc.dir))
			if loader != nil {
				_ = loader.Close()
			}

			if err == nil {
				t.Fatalf("lua.Load(%q) succeeded; want error", tc.dir)
			}

			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want to mention %q", err, want)
				}
			}
		})
	}
}

func TestLoad_pugTemplatesUseScriptFuncs(t *testing.T) {
	loader, fsys := loadFS(t, "pug")
	engine := bundleEngine(t, fsys, loader, map[string]view.Preprocessor{
		".pug": jade.Preprocess,
	})

	out := render(t, engine, "page", nil)
	if !strings.Contains(out, "pug:world") {
		t.Errorf("pug output = %q, want pug:world", out)
	}
}

func TestLoad_nilFSAndClose(t *testing.T) {
	if _, err := lua.Load(nil); err == nil {
		t.Error("lua.Load(nil) returned nil error")
	}

	loader, _ := loadFS(t, "loadonce")

	if err := loader.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}

	if err := loader.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}
