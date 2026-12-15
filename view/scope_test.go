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

func scopeFS(t *testing.T, dir string) fs.FS {
	t.Helper()

	return subFS(t, testFS, "testdata/scopes/"+dir)
}

func addScope(t *testing.T, tree *view.ScopeTree, dir, source string, funcs template.FuncMap, data map[string]any) {
	t.Helper()

	if err := tree.Add(dir, source, funcs, data); err != nil {
		t.Fatalf("ScopeTree.Add(%q, %q): %v", dir, source, err)
	}
}

func appScopes(t *testing.T) *view.ScopeTree {
	t.Helper()

	tree := view.NewScopeTree()
	addScope(t, tree, "", "root.go", template.FuncMap{
		"rootFunc": func() string { return "root-fn" },
		"label":    func(s string) string { return "root:" + s },
	}, map[string]any{
		"site":  "root-site",
		"brand": "root-brand",
	})
	addScope(t, tree, "admin", "admin.go", template.FuncMap{
		"label": func(s string) string { return "admin:" + s },
	}, map[string]any{
		"brand": "admin-brand",
	})
	addScope(t, tree, "reports", "reports.go", template.FuncMap{
		"label": func(s string) string { return "reports:" + s },
	}, map[string]any{
		"brand": "reports-brand",
	})

	return tree
}

func renderString(t *testing.T, engine *view.Engine, name string, data any) string {
	t.Helper()

	var out bytes.Buffer
	if err := engine.Render(nil, &out, name, data); err != nil {
		t.Fatalf("Render(%q): %v", name, err)
	}

	return out.String()
}

func partialString(t *testing.T, engine *view.Engine, block string, data any) string {
	t.Helper()

	var out bytes.Buffer
	if err := engine.Partial(&out, block, data); err != nil {
		t.Fatalf("Partial(%q): %v", block, err)
	}

	return out.String()
}

func TestEngine_directoryScopesInheritShadowAndIsolate(t *testing.T) {
	engine, err := view.New(scopeFS(t, "app"), view.WithExtension(".tmpl"), view.WithScopes(appScopes(t)))
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	rootOut := renderString(t, engine, "pages/home", nil)
	wantRoot := "<main>root:home|root-brand|<header>root-fn|root-site</header></main>"
	if !strings.Contains(rootOut, wantRoot) {
		t.Errorf("pages/home output = %q, want to contain %q", rootOut, wantRoot)
	}

	adminOut := renderString(t, engine, "admin/page", map[string]any{})
	wantAdmin := "<section>admin:page|admin-brand|<header>root-fn|root-site</header>|<article>admin:card|admin-brand</article></section>"
	if !strings.Contains(adminOut, wantAdmin) {
		t.Errorf("admin/page output = %q, want to contain %q", adminOut, wantAdmin)
	}

	deepOut := renderString(t, engine, "admin/deep/leaf", nil)
	if !strings.Contains(deepOut, "<p>admin:leaf|admin-brand</p>") {
		t.Errorf("admin/deep/leaf output = %q, want inherited admin scope", deepOut)
	}

	reportsOut := renderString(t, engine, "reports/page", nil)
	wantReports := "<section>reports:page|reports-brand|<header>root-fn|root-site</header></section>"
	if !strings.Contains(reportsOut, wantReports) {
		t.Errorf("reports/page output = %q, want to contain %q", reportsOut, wantReports)
	}

	override := map[string]any{"brand": "handler-brand", "site": "handler-site"}
	overrideOut := renderString(t, engine, "admin/page", override)
	if !strings.Contains(overrideOut, "<header>root-fn|handler-site</header>") {
		t.Errorf("handler data did not override scope data: %q", overrideOut)
	}

	if !strings.Contains(overrideOut, "admin:page|handler-brand|") {
		t.Errorf("handler data did not override child shadowed data: %q", overrideOut)
	}

	if len(override) != 2 || override["brand"] != "handler-brand" {
		t.Errorf("Render mutated caller data map: %#v", override)
	}

	typedOut := renderString(t, engine, "admin/typed", pageRoot{Title: "typed"})
	if !strings.Contains(typedOut, "admin:typed|typed") {
		t.Errorf("struct-root output = %q, want child funcs without data merging", typedOut)
	}
}

func TestEngine_partialDispatchSelectsScopeByTemplatePath(t *testing.T) {
	engine, err := view.NewBundle(view.Bundle{
		Templates:  scopeFS(t, "app"),
		Extensions: []string{".tmpl"},
		Scopes:     appScopes(t),
	})
	if err != nil {
		t.Fatalf("NewBundle: %v", err)
	}

	cases := []struct {
		block string
		data  any
		want  string
	}{
		{"pages/card", nil, "<article>root:card|root-brand</article>"},
		{"admin/card", nil, "<article>admin:card|admin-brand</article>"},
		{"reports/card", nil, "<article>reports:card|reports-brand</article>"},
		{"admin/card", map[string]any{"brand": "handler-brand"}, "<article>admin:card|handler-brand</article>"},
		{"partials/header", nil, "<header>root-fn|root-site</header>"},
	}

	for _, tc := range cases {
		got := partialString(t, engine, tc.block, tc.data)
		if !strings.Contains(got, tc.want) {
			t.Errorf("Partial(%q) = %q, want to contain %q", tc.block, got, tc.want)
		}
	}

	if engine.Lookup("admin/card") == nil {
		t.Error("Lookup(admin/card) = nil, want admin-scoped block")
	}

	if engine.Lookup("partials/header") == nil {
		t.Error("Lookup(partials/header) = nil, want inherited partial")
	}

	names := engine.Names()
	for _, want := range []string{"pages/home", "admin/card", "reports/card", "partials/header"} {
		if !strings.Contains(names, want) {
			t.Errorf("Names() = %q, want to contain %q", names, want)
		}
	}

	if err := engine.Partial(&bytes.Buffer{}, "admin/missing", nil); err == nil {
		t.Error("Partial(admin/missing) returned nil error")
	}
}

func TestEngine_siblingScopesAreIsolated(t *testing.T) {
	tree := view.NewScopeTree()
	addScope(t, tree, "admin", "admin.go", template.FuncMap{
		"adminOnly": func() string { return "admin-only" },
	}, nil)
	addScope(t, tree, "reports", "reports.go", template.FuncMap{
		"reportsOnly": func() string { return "reports-only" },
	}, nil)

	_, err := view.NewBundle(view.Bundle{
		Templates:  scopeFS(t, "leak"),
		Extensions: []string{".tmpl"},
		Scopes:     tree,
	})
	if err == nil {
		t.Fatal("NewBundle succeeded; sibling scope func leaked into reports scope")
	}

	if !strings.Contains(err.Error(), "adminOnly") {
		t.Errorf("error = %q, want missing adminOnly function", err)
	}
}

func TestScopeTree_duplicateNamesInSameScopeNameBothSources(t *testing.T) {
	tree := view.NewScopeTree()
	addScope(t, tree, "pages", "scripts/a.lua", template.FuncMap{
		"greet": func() string { return "a" },
	}, nil)

	err := tree.Add("pages", "scripts/b.lua", template.FuncMap{
		"greet": func() string { return "b" },
	}, nil)
	if err == nil {
		t.Fatal("duplicate func in same scope returned nil error")
	}

	for _, want := range []string{"greet", "scripts/a.lua", "scripts/b.lua"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("duplicate error = %q, want to mention %q", err, want)
		}
	}

	tree = view.NewScopeTree()
	addScope(t, tree, "pages", "scripts/a.lua", nil, map[string]any{"brand": "a"})

	err = tree.Add("pages", "scripts/b.lua", template.FuncMap{
		"brand": func() string { return "b" },
	}, nil)
	if err == nil {
		t.Fatal("duplicate func/data name in same scope returned nil error")
	}

	for _, want := range []string{"brand", "scripts/a.lua", "scripts/b.lua"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("cross-kind duplicate error = %q, want to mention %q", err, want)
		}
	}

	tree = view.NewScopeTree()
	err = tree.Add("", "scripts/c.lua", template.FuncMap{
		"same": func() string { return "fn" },
	}, map[string]any{"same": "value"})
	if err == nil {
		t.Fatal("same-source func/data collision returned nil error")
	}

	if !strings.Contains(err.Error(), "scripts/c.lua") || !strings.Contains(err.Error(), "same") {
		t.Errorf("same-source duplicate error = %q, want source and name", err)
	}
}

func TestEngine_rootOnlyScopesPreserveSingleScopeBehavior(t *testing.T) {
	tree := view.NewScopeTree()
	addScope(t, tree, "", "root.go", template.FuncMap{
		"greet": func(s string) string { return "hello:" + s },
	}, map[string]any{
		"brand": "root-brand",
	})

	engine, err := view.NewBundle(view.Bundle{
		Templates:  scopeFS(t, "rootonly"),
		Extensions: []string{".tmpl"},
		Scopes:     tree,
	})
	if err != nil {
		t.Fatalf("NewBundle: %v", err)
	}

	out := renderString(t, engine, "pages/page", nil)
	want := "hello:page|root-brand|hello:card"
	if !strings.Contains(out, want) {
		t.Errorf("root-only output = %q, want to contain %q", out, want)
	}

	partial := partialString(t, engine, "partials/card", nil)
	if !strings.Contains(partial, "hello:card") {
		t.Errorf("root-only partial = %q, want hello:card", partial)
	}
}

func TestEngine_pugIncludeAndExtendsUseCallerScope(t *testing.T) {
	fsys := scopeFS(t, "pug")
	compiler := jade.New(fsys)

	tree := view.NewScopeTree()
	addScope(t, tree, "", "root.go", template.FuncMap{
		"scopeName": func(s string) string { return "root:" + s },
	}, nil)
	addScope(t, tree, "pages", "pages.go", template.FuncMap{
		"scopeName": func(s string) string { return "pages:" + s },
	}, nil)
	addScope(t, tree, "components/button", "button.go", template.FuncMap{
		"scopeName": func(s string) string { return "button:" + s },
	}, nil)

	engine, err := view.NewBundle(view.Bundle{
		Templates: fsys,
		Preprocessors: map[string]view.Preprocessor{
			".pug": compiler.Preprocess,
		},
		Scopes: tree,
	})
	if err != nil {
		t.Fatalf("NewBundle: %v", err)
	}

	buttonOut := renderString(t, engine, "components/button/button", nil)
	if !strings.Contains(buttonOut, "button:button") {
		t.Errorf("components/button/button output = %q, want button:button", buttonOut)
	}

	layoutOut := renderString(t, engine, "layouts/base", nil)
	if !strings.Contains(layoutOut, "root:layout") {
		t.Errorf("layouts/base output = %q, want root:layout", layoutOut)
	}

	hostOut := renderString(t, engine, "pages/host", nil)
	for _, want := range []string{"pages:page", "pages:button"} {
		if !strings.Contains(hostOut, want) {
			t.Errorf("pages/host output = %q, want caller-scope %q", hostOut, want)
		}
	}

	if strings.Contains(hostOut, "button:button") {
		t.Errorf("included component scope leaked into caller: %q", hostOut)
	}

	extendsOut := renderString(t, engine, "pages/extends", nil)
	for _, want := range []string{"pages:layout", "pages:extends"} {
		if !strings.Contains(extendsOut, want) {
			t.Errorf("pages/extends output = %q, want caller-scope %q", extendsOut, want)
		}
	}

	if strings.Contains(extendsOut, "root:layout") {
		t.Errorf("extended layout scope leaked into caller: %q", extendsOut)
	}
}
