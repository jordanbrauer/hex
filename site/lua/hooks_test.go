package lua_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/yuin/goldmark"

	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
)

// buildWithHooks loads one fixture script set into a fresh environment and
// registry, then builds one of the shared hooks content trees.
func buildWithHooks(t *testing.T, content, scripts string) (*site.Site, *hexlua.Environment, *hooks.Registry, error) {
	t.Helper()

	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	blocks := lua.NewBlocks()
	registry := hooks.New()

	installModule(t, env, lua.Bindings{Blocks: blocks, Hooks: registry})

	if scripts != "" {
		if err := lua.LoadFS(env, sub(t, "hooks/scripts/"+scripts)); err != nil {
			return nil, env, registry, err
		}
	}

	built, err := site.Build(context.Background(), site.Options{
		Source:     sub(t, "hooks/"+content),
		Extensions: []goldmark.Extender{blocks.Extension()},
		Hooks:      registry,
		Info: site.SiteInfo{
			Title:       "Hooks Test",
			Description: "A test site.",
			GitHubURL:   "https://example.com/repo",
		},
		Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
	})

	return built, env, registry, err
}

// captureLog redirects slog.Default for the duration of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))

	t.Cleanup(func() { slog.SetDefault(prev) })

	return &buf
}

// global returns one of the string globals a fixture script wrote.
func global(t *testing.T, env *hexlua.Environment, name string) string {
	t.Helper()

	value := env.GetGlobal(name)
	if value.String() == "nil" {
		t.Fatalf("global %q was never written", name)
	}

	return value.String()
}

// redirectPairs renders a site's validated redirects as "from -> to" strings in
// the sorted order Site.Redirects returns.
func redirectPairs(built *site.Site) []string {
	out := make([]string, 0, len(built.Redirects()))

	for _, r := range built.Redirects() {
		out = append(out, r.From+" -> "+r.To)
	}

	return out
}

func TestFilter_luaMarkdownHTMLShapesBuildOutput(t *testing.T) {
	built, _, registry, err := buildWithHooks(t, "content", "main")
	if err != nil {
		t.Fatalf("build with Lua filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	if !registry.HasFilters(hooks.MarkdownHTML) {
		t.Error("Lua filter did not reach the registry")
	}

	one := built.Entry("/guides/one")
	if one == nil {
		t.Fatal("/guides/one entry missing")
	}

	html := string(one.HTML)

	want := []string{"<!-- p5 -->", "<!-- p10 -->", `id="lua-filter"`, "<!-- a30 -->", "<!-- b30 -->"}
	last := -1

	for _, marker := range want {
		at := strings.Index(html, marker)
		if at < 0 {
			t.Fatalf("filter output %q missing from HTML: %.400q", marker, html)
		}

		if at < last {
			t.Errorf("filter %q ran out of priority order: %.400q", marker, html)
		}

		last = at
	}

	if !strings.Contains(html, "filtered Guide One") {
		t.Errorf("Lua filter did not receive the page context: %.400q", html)
	}

	home := string(built.Entry("/index").HTML)
	if strings.Contains(home, `id="lua-filter"`) {
		t.Errorf("slug-scoped filter leaked onto another page: %.300q", home)
	}

	// A markdown.html filter must not leak into the derived plaintext.
	if strings.Contains(one.Text, "<!--") {
		t.Errorf("HTML filter leaked into plaintext: %.300q", one.Text)
	}
}

func TestFilter_failingLuaFilterFailsTheBuild(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "content", "failing")
	if built != nil {
		_ = built.Close()
	}

	if err == nil {
		t.Fatal("build succeeded with a failing Lua filter")
	}

	for _, want := range []string{"boom", `filter "markdown.html"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("build error = %v, want it to mention %q", err, want)
		}
	}
}

func TestFilter_wrongReturnTypeFailsTheBuild(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "content", "wrong-type")
	if built != nil {
		_ = built.Close()
	}

	if err == nil || !strings.Contains(err.Error(), "want string") {
		t.Fatalf("build with a number-returning html filter = %v, want a type error", err)
	}
}

func TestAction_failingActionLogsAndContinues(t *testing.T) {
	logs := captureLog(t)

	built, env, _, err := buildWithHooks(t, "content", "failing-action")
	if err != nil {
		t.Fatalf("build with a failing action: %v", err)
	}

	defer func() { _ = built.Close() }()

	logged := logs.String()

	if !strings.Contains(logged, "action failed") || !strings.Contains(logged, "action boom") {
		t.Errorf("failing action was not logged: %q", logged)
	}

	if got := global(t, env, "hook_log"); got != "ran;" {
		t.Errorf("later action did not run after a failure: hook_log = %q", got)
	}
}

func TestAction_lifecycleActionsRunInPriorityOrder(t *testing.T) {
	built, env, _, err := buildWithHooks(t, "content", "main")
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	defer func() { _ = built.Close() }()

	got := global(t, env, "hook_log")

	if !strings.HasPrefix(got, "before:0;before2;") {
		t.Errorf("build.before actions ran out of order: hook_log = %q", got)
	}

	if !strings.HasSuffix(got, "after:4:Hooks Test;") {
		t.Errorf("build.after did not see the assembled corpus: hook_log = %q", got)
	}

	if !strings.Contains(got, "rendered:/guides/one;") {
		t.Errorf("page.rendered did not see each page: hook_log = %q", got)
	}

	if strings.Index(got, "rendered:") > strings.Index(got, "after:") {
		t.Errorf("page.rendered ran after build.after: hook_log = %q", got)
	}
}

func TestFilter_siteEntriesAndEntryIncludeReshapeTheCorpus(t *testing.T) {
	baseline, _, _, err := buildWithHooks(t, "content", "")
	if err != nil {
		t.Fatalf("baseline build: %v", err)
	}

	defer func() { _ = baseline.Close() }()

	want := []string{}

	for _, e := range baseline.Entries() {
		want = append(want, e.Slug)
	}

	built, _, _, err := buildWithHooks(t, "content", "site")
	if err != nil {
		t.Fatalf("build with scan/site filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	got := []string{}

	for _, e := range built.Entries() {
		got = append(got, e.Slug)
	}

	// entry.include drops the draft page; site.entries reverses the rest.
	expected := make([]string, 0, len(want))

	for i := len(want) - 1; i >= 0; i-- {
		if want[i] != "/guides/two" {
			expected = append(expected, want[i])
		}
	}

	if strings.Join(got, ",") != strings.Join(expected, ",") {
		t.Fatalf("entries = %v, want %v (draft dropped, corpus reversed) from baseline %v", got, expected, want)
	}
}

func TestFilter_entryHooksRewriteContentAndIndexes(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "content", "entry")
	if err != nil {
		t.Fatalf("build with entry filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	one := built.Entry("/guides/one")
	if one == nil {
		t.Fatal("/guides/one entry missing")
	}

	if one.Title != "Guide One (final)" {
		t.Errorf("entry.finalized title = %q, want %q", one.Title, "Guide One (final)")
	}

	if len(one.Meta.Tags) != 1 || one.Meta.Tags[0] != "rewritten" {
		t.Errorf("entry.frontmatter tags = %v, want [rewritten]", one.Meta.Tags)
	}

	if len(one.TOC) == 0 || !strings.HasPrefix(one.TOC[0].Text, "F:") {
		t.Errorf("page.toc replacement missing: %+v", one.TOC)
	}

	if !strings.Contains(one.Text, "Body-filtered") || !strings.HasSuffix(one.Text, "plaintext-tail") {
		t.Errorf("markdown.source/page.plaintext replacement missing: %.300q", one.Text)
	}

	if !strings.Contains(string(one.HTML), "Body-filtered") {
		t.Errorf("markdown.source did not reach the HTML: %.300q", one.HTML)
	}

	hits, err := built.Search(context.Background(), "lua-doc-summary", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(hits) == 0 {
		t.Error("search.document replacement did not reach the index")
	}
}

func TestFilter_luaPageMetaReadsAndPreservesAuthoredRedirects(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "redirects-content", "redirects-preserve")
	if err != nil {
		t.Fatalf("build with redirect-preserving filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	want := []string{
		"/legacy/one -> /guides/one",
		"/old-one -> /guides/one",
		"/old-two -> /guides/two",
	}

	got := redirectPairs(built)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Redirects() = %v, want authored redirects preserved as %v", got, want)
	}
}

func TestFilter_luaPageMetaReplacesAndNormalizesRedirects(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "redirects-content", "redirects-set")
	if err != nil {
		t.Fatalf("build with redirect-setting filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	want := []string{
		"/moved/one -> /guides/one",
		"/moved/two -> /guides/two",
		"/old/one -> /guides/one",
	}

	got := redirectPairs(built)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Redirects() = %v, want hook-set replacements like %v", got, want)
	}

	for _, authored := range []string{"/old-one", "/legacy/one", "/old-two"} {
		if _, ok := built.Redirect(authored); ok {
			t.Errorf("authored redirect %q survived a replacement list", authored)
		}
	}
}

func TestFilter_luaPageMetaClearsRedirects(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "redirects-content", "redirects-clear")
	if err != nil {
		t.Fatalf("build with redirect-clearing filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	if got := built.Redirects(); len(got) != 0 {
		t.Fatalf("Redirects() = %+v, want none after hooks returned empty lists", got)
	}
}

func TestFilter_luaPageMetaChainsRedirectReplacementsAndKeepsUntouchedLists(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "redirects-content", "redirects-merge")
	if err != nil {
		t.Fatalf("build with chained redirect filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	want := []string{
		"/first -> /guides/one",
		"/old-two -> /guides/two",
		"/second -> /guides/one",
	}

	got := redirectPairs(built)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Redirects() = %v, want chained replacements and untouched authored lists as %v", got, want)
	}
}

func TestFilter_luaRedirectFailuresMirrorFrontmatterValidation(t *testing.T) {
	cases := []struct {
		script string
		want   string
		origin string
	}{
		{"redirects-invalid-reserved", "collides with the search page", "guides/one.md"},
		{"redirects-invalid-extension", "extensionless", "guides/one.md"},
		{"redirects-invalid-collision", "is the slug of", "guides/one.md"},
		{"redirects-invalid-type", "meta.redirect_from: want table, got string", ""},
		{"redirects-invalid-element", "redirect_from[2]: want string, got number", ""},
	}

	for _, tc := range cases {
		t.Run(tc.script, func(t *testing.T) {
			built, _, _, err := buildWithHooks(t, "redirects-content", tc.script)
			if built != nil {
				_ = built.Close()
			}

			if err == nil {
				t.Fatalf("build accepted %s", tc.script)
			}

			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("build error = %v, want it to mention %q", err, tc.want)
			}

			if tc.origin != "" && !strings.Contains(err.Error(), tc.origin) {
				t.Errorf("build error = %v, want it to name the declaring file %q", err, tc.origin)
			}
		})
	}
}

func TestFilter_contextTablesMatchDecision14(t *testing.T) {
	// The fixture script asserts every documented page and site context field
	// from inside Lua; a shape drift fails the load or the build.
	built, _, _, err := buildWithHooks(t, "content", "context")
	if err != nil {
		t.Fatalf("Lua context assertions failed: %v", err)
	}

	defer func() { _ = built.Close() }()
}

func TestFilter_registrationMisuseIsReportedToLua(t *testing.T) {
	// The fixture script asserts the (nil, errTable) tuple for an unknown hook
	// name, a filter registered as an action, and a non-integer priority.
	built, _, _, err := buildWithHooks(t, "content", "naming")
	if err != nil {
		t.Fatalf("Lua registration-error assertions failed: %v", err)
	}

	defer func() { _ = built.Close() }()
}

func TestFilter_withoutHookRegistryReportsMissingBinding(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	installModule(t, env, lua.Bindings{Blocks: lua.NewBlocks()})

	err := env.ExecString(`
		local site = require("site")
		local ok, err = site.filter("markdown.html", function(html, page) return html end)
		assert(ok == nil and err ~= nil, "missing registry was accepted")
		assert(string.find(tostring(err), "site.hooks"), "message: " .. tostring(err))
	`, "no_hooks.lua")
	if err != nil {
		t.Fatalf("ExecString: %v", err)
	}
}

func TestFilter_registrationAfterFreezeFails(t *testing.T) {
	env := hexlua.New()
	t.Cleanup(func() { _ = env.Close() })

	registry := hooks.New()
	registry.Freeze()

	installModule(t, env, lua.Bindings{Blocks: lua.NewBlocks(), Hooks: registry})

	err := env.ExecString(`
		local site = require("site")
		local ok, err = site.filter("markdown.html", function(html, page) return html end)
		assert(ok == nil and err ~= nil, "registration after freeze was accepted")
		assert(string.find(tostring(err), "frozen"), "message: " .. tostring(err))
	`, "frozen.lua")
	if err != nil {
		t.Fatalf("ExecString: %v", err)
	}
}

func TestBlock_stillRendersAlongsideFilters(t *testing.T) {
	built, _, _, err := buildWithHooks(t, "blocks-content", "main")
	if err != nil {
		t.Fatalf("build with a block and filters: %v", err)
	}

	defer func() { _ = built.Close() }()

	html := string(built.Entry("/index").HTML)

	if !strings.Contains(html, `<p class="greeting">Hello, World!</p>`) {
		t.Errorf("site.block handler did not render: %.300q", html)
	}

	if !strings.Contains(html, "<!-- p5 -->") {
		t.Errorf("filters did not run alongside the block: %.300q", html)
	}
}
