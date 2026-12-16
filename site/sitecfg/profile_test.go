package sitecfg_test

import (
	"bytes"
	"context"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/sitecfg"
)

//go:embed testdata/profile
var profileFixtureFS embed.FS

//go:embed testdata/explicit
var explicitFixtureFS embed.FS

//go:embed testdata/scripts
var scriptsFixtureFS embed.FS

//go:embed testdata/badscripts
var badScriptsFixtureFS embed.FS

// fixtureTheme is the shared site theme fixture, so profile resolution can
// load a real theme without inventing one per test.
const fixtureTheme = "../export/testdata/theme"

func sub(t *testing.T, fsys fs.FS, dir string) fs.FS {
	t.Helper()

	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		t.Fatalf("sub %s: %v", dir, err)
	}

	return sub
}

func TestResolveProfile_loadsScriptsFromSourceAndAppliesSiteTomlConfig(t *testing.T) {
	source := sub(t, profileFixtureFS, "testdata/profile")

	prof, err := sitecfg.ResolveProfile(sitecfg.ProfileOptions{
		Source:   source,
		ThemeDir: fixtureTheme,
	})
	if err != nil {
		t.Fatalf("ResolveProfile: %v", err)
	}

	t.Cleanup(func() { _ = prof.Close() })

	if prof.Info.Title != "Profile Fixture" || prof.Info.Description != "Profile fixture description." ||
		prof.Info.GitHubURL != "https://example.com/profile" {
		t.Errorf("Info = %+v, want site.toml identity", prof.Info)
	}

	if prof.Mark.GFM || prof.Mark.Footnotes || !prof.Mark.DefinitionList || !prof.Mark.Unsafe {
		t.Errorf("Mark = %+v, want every site.toml markdown override", prof.Mark)
	}

	if prof.IndexBudget != 512 {
		t.Errorf("IndexBudget = %d, want 512 from site.toml", prof.IndexBudget)
	}

	if prof.AssetPrefix != "/static/" {
		t.Errorf("AssetPrefix = %q, want /static/ from site.toml", prof.AssetPrefix)
	}

	if prof.Layout.Theme != fixtureTheme {
		t.Errorf("Layout.Theme = %q, want %q", prof.Layout.Theme, fixtureTheme)
	}

	if names := prof.Blocks.Names(); len(names) != 1 || names[0] != "note" {
		t.Fatalf("Blocks.Names() = %v, want [note] loaded from the content source", names)
	}

	if !prof.Hooks.HasFilters(hooks.MarkdownHTML) {
		t.Fatal("script filter did not load into the profile hook registry")
	}

	if len(prof.Extensions) != 1 {
		t.Fatalf("Extensions = %d, want the Lua block extension", len(prof.Extensions))
	}

	opts := prof.SiteOptions()
	if opts.Source == nil || opts.Hooks != prof.Hooks || opts.AssetPrefix != "/static/" || len(opts.Extensions) != 1 {
		t.Errorf("SiteOptions = %+v, want resolved source/hooks/extensions/prefix", opts)
	}

	built, err := site.Build(context.Background(), opts)
	if err != nil {
		t.Fatalf("site.Build: %v", err)
	}

	defer func() { _ = built.Close() }()

	entry := built.Entry("/index")
	if entry == nil {
		t.Fatal("/index entry missing")
	}

	html := string(entry.HTML)
	for _, want := range []string{
		`<span id="raw">html</span>`,
		`<aside class="profile-note" data-args="profile">`,
		`<p id="profile-filter">/index</p>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("profile HTML missing %q: %.400q", want, html)
		}
	}
}

func TestResolveProfile_usesExplicitHooksBlocksAndScripts(t *testing.T) {
	registry := hooks.New()
	if err := hooks.AddFilter(registry, hooks.MarkdownHTML, hooks.DefaultPriority, func(html string, _ hooks.PageContext) (string, error) {
		return html + `<p id="go-filter">go</p>`, nil
	}); err != nil {
		t.Fatalf("AddFilter: %v", err)
	}

	blocks := lua.NewBlocks()
	blocks.Register("badge", func(ctx lua.BlockContext) (string, error) {
		return `<span class="go-badge">` + ctx.Body + `</span>`, nil
	})

	scripts := sub(t, scriptsFixtureFS, "testdata/scripts")

	prof, err := sitecfg.ResolveProfile(sitecfg.ProfileOptions{
		Source:   sub(t, explicitFixtureFS, "testdata/explicit"),
		ThemeDir: fixtureTheme,
		Hooks:    registry,
		Blocks:   blocks,
		Scripts:  scripts,
	})
	if err != nil {
		t.Fatalf("ResolveProfile: %v", err)
	}

	t.Cleanup(func() { _ = prof.Close() })

	if prof.Hooks != registry || prof.Blocks != blocks {
		t.Error("explicit registry/blocks were not used by the profile")
	}

	if names := prof.Blocks.Names(); len(names) != 2 || names[0] != "badge" || names[1] != "note" {
		t.Fatalf("Blocks.Names() = %v, want [badge note] (Go + script handlers)", names)
	}

	built, err := site.Build(context.Background(), prof.SiteOptions())
	if err != nil {
		t.Fatalf("site.Build: %v", err)
	}

	defer func() { _ = built.Close() }()

	html := string(built.Entry("/index").HTML)
	for _, want := range []string{
		`<span class="go-badge">go body</span>`,
		`<aside class="override-note">script body</aside>`,
		`<p id="go-filter">go</p>`,
		`<p id="override-filter">/index</p>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("explicit profile HTML missing %q: %.400q", want, html)
		}
	}
}

func TestResolveProfile_reportsBadScriptsWithTheirPath(t *testing.T) {
	_, err := sitecfg.ResolveProfile(sitecfg.ProfileOptions{
		Source:   sub(t, profileFixtureFS, "testdata/profile"),
		ThemeDir: fixtureTheme,
		Scripts:  sub(t, badScriptsFixtureFS, "testdata/badscripts"),
	})
	if err == nil || !strings.Contains(err.Error(), "broken.lua") {
		t.Fatalf("ResolveProfile with a broken script = %v, want an error naming broken.lua", err)
	}
}

func TestResolveProfile_resolvesAPISpecFromContentSiteToml(t *testing.T) {
	content := t.TempDir()

	writeSiteFixture(t, content, "local.toml")

	jsonSpec := apiFixture(t, "openapi.json")
	if err := os.WriteFile(filepath.Join(content, "openapi.json"), jsonSpec, 0o600); err != nil {
		t.Fatalf("write openapi.json: %v", err)
	}

	prof, err := sitecfg.ResolveProfile(sitecfg.ProfileOptions{
		Dir:      content,
		ThemeDir: fixtureTheme,
	})
	if err != nil {
		t.Fatalf("ResolveProfile: %v", err)
	}

	t.Cleanup(func() { _ = prof.Close() })

	if !prof.API.Enabled() || prof.API.SpecURL != "/api/openapi.json" || prof.API.SpecName != "openapi.json" {
		t.Errorf("Profile.API = %+v, want enabled local API spec", prof.API)
	}

	if !bytes.Equal(prof.API.Spec, jsonSpec) {
		t.Errorf("Profile.API.Spec = %q, want fixture bytes", prof.API.Spec)
	}

	if opts := prof.SiteOptions(); !opts.API.Enabled() || opts.API.SpecURL != prof.API.SpecURL {
		t.Errorf("SiteOptions().API = %+v, want profile API", opts.API)
	}
}

func TestResolveProfile_themeTemplateScriptsFeedRenderOptions(t *testing.T) {
	prof, err := sitecfg.ResolveProfile(sitecfg.ProfileOptions{
		Source:   sub(t, profileFixtureFS, "testdata/profile"),
		ThemeDir: fixtureTheme,
	})
	if err != nil {
		t.Fatalf("ResolveProfile: %v", err)
	}

	t.Cleanup(func() { _ = prof.Close() })

	built, err := site.Build(context.Background(), prof.SiteOptions())
	if err != nil {
		t.Fatalf("site.Build: %v", err)
	}

	defer func() { _ = built.Close() }()

	r, err := render.New(built, prof.RenderOptions(true))
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}

	defer func() { _ = r.Close() }()

	var out bytes.Buffer
	if err := r.Index(&out); err != nil {
		t.Fatalf("render index: %v", err)
	}

	if !strings.Contains(out.String(), "scripted:Profile Fixture|ThemeScript|teal-badge|fennel-badge") {
		t.Errorf("theme template scripts did not reach the profile renderer: %.400q", out.String())
	}
}
