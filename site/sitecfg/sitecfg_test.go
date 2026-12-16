package sitecfg_test

import (
	"bytes"
	"embed"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/sitecfg"
	"github.com/jordanbrauer/hex/site/theme"
	"github.com/jordanbrauer/hex/view"
)

// layoutFixture is a content site.toml declaring its own theme/assets layout.
//
//go:embed testdata/site.toml
var layoutFixture []byte

// markdownFixture overrides every [markdown] key in site.toml.
//
//go:embed testdata/markdown.toml
var markdownFixture []byte

//go:embed testdata/api
var apiFixtureFS embed.FS

// apiFixture reads one embedded API spec fixture.
func apiFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := apiFixtureFS.ReadFile("testdata/api/" + name)
	if err != nil {
		t.Fatalf("read api fixture %s: %v", name, err)
	}

	return data
}

// project creates a temp project root with a content directory plus the named
// sibling directories (paths relative to the root), returning both. Sibling
// dirs are how a project like docs/wiki is laid out.
func project(t *testing.T, siblings ...string) (string, string) {
	t.Helper()

	root := t.TempDir()
	content := filepath.Join(root, "content")

	for _, dir := range append([]string{"content"}, siblings...) {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	return root, content
}

// mkdirs creates absolute directories, returning the last one.
func mkdirs(t *testing.T, dirs ...string) string {
	t.Helper()

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	return dirs[len(dirs)-1]
}

func TestResolveLayout_themePrecedence(t *testing.T) {
	root, content := project(t, "theme", "brand", "content/theme")

	flagDir := mkdirs(t, filepath.Join(root, "flag-theme"))
	configured := &sitecfg.SiteFile{Theme: "../brand"}

	cases := []struct {
		name string
		sf   *sitecfg.SiteFile
		flag string
		want string
	}{
		{
			name: "flag wins over site.toml and the sibling layout",
			sf:   configured,
			flag: flagDir,
			want: flagDir,
		},
		{
			name: "site.toml wins over the sibling layout",
			sf:   configured,
			want: filepath.Join(root, "brand"),
		},
		{
			name: "content theme dir wins over the parent theme dir",
			want: filepath.Join(content, "theme"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sitecfg.ResolveLayout(content, tc.sf, tc.flag, "").Theme; got != tc.want {
				t.Errorf("Theme = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveLayout_themeFallsBackToTheParentDirectory(t *testing.T) {
	root, content := project(t, "theme")

	if got, want := sitecfg.ResolveLayout(content, nil, "", "").Theme, filepath.Join(root, "theme"); got != want {
		t.Errorf("Theme = %q, want the parent sibling %q", got, want)
	}
}

func TestResolveLayout_themeNamesTheConventionalPathWhenNothingResolves(t *testing.T) {
	_, content := project(t)

	// The loader turns this into an error naming <content>/theme, so a
	// project with no theme anywhere reads as the conventional mistake.
	if got, want := sitecfg.ResolveLayout(content, nil, "", "").Theme, filepath.Join(content, "theme"); got != want {
		t.Errorf("Theme = %q, want %q", got, want)
	}
}

func TestResolveLayout_themeTakesAbsoluteSiteTomlPathsAsGiven(t *testing.T) {
	root, content := project(t)

	brand := mkdirs(t, filepath.Join(root, "elsewhere", "brand"))

	if got := sitecfg.ResolveLayout(content, &sitecfg.SiteFile{Theme: brand}, "", "").Theme; got != brand {
		t.Errorf("Theme = %q, want the absolute site.toml path %q", got, brand)
	}
}

func TestResolveLayout_skipsADeclaredButMissingThemeDir(t *testing.T) {
	_, content := project(t, "content/theme")

	// Symmetric with assets: a declared theme dir that is not there falls
	// through to the conventional layout instead of failing the run.
	configured := &sitecfg.SiteFile{Theme: "../not-there"}

	if got, want := sitecfg.ResolveLayout(content, configured, "", "").Theme, filepath.Join(content, "theme"); got != want {
		t.Errorf("Theme = %q, want the sibling fallback %q", got, want)
	}
}

func TestResolveLayout_assetsPrecedence(t *testing.T) {
	root, content := project(t, "public", "bundle", "content/public")

	flagDir := mkdirs(t, filepath.Join(root, "flag-assets"))
	configured := &sitecfg.SiteFile{Assets: "../bundle"}

	cases := []struct {
		name string
		sf   *sitecfg.SiteFile
		flag string
		want string
	}{
		{
			name: "flag wins over site.toml and the sibling layout",
			sf:   configured,
			flag: flagDir,
			want: flagDir,
		},
		{
			name: "site.toml wins over the sibling layout",
			sf:   configured,
			want: filepath.Join(root, "bundle"),
		},
		{
			name: "parent public dir wins over the content public dir",
			want: filepath.Join(root, "public"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sitecfg.ResolveLayout(content, tc.sf, "", tc.flag).Assets; got != tc.want {
				t.Errorf("Assets = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveLayout_assetsFallBackToTheContentPublicDir(t *testing.T) {
	_, content := project(t, "content/public")

	if got, want := sitecfg.ResolveLayout(content, nil, "", "").Assets, filepath.Join(content, "public"); got != want {
		t.Errorf("Assets = %q, want the content sibling %q", got, want)
	}
}

func TestResolveLayout_skipsADeclaredButUnbuiltAssetsDir(t *testing.T) {
	root, content := project(t, "public")

	// A declared frontend build that does not exist yet (vite output is
	// not committed) must not fail the run: it falls through to the
	// sibling layout.
	configured := &sitecfg.SiteFile{Assets: "../not-built-yet"}

	if got, want := sitecfg.ResolveLayout(content, configured, "", "").Assets, filepath.Join(root, "public"); got != want {
		t.Errorf("Assets = %q, want the sibling fallback %q", got, want)
	}

	_, bare := project(t)

	if got := sitecfg.ResolveLayout(bare, configured, "", "").Assets; got != "" {
		t.Errorf("Assets = %q, want no assets when nothing is built", got)
	}
}

func TestResolveLayout_assetsAreOptional(t *testing.T) {
	_, content := project(t)

	if got := sitecfg.ResolveLayout(content, nil, "", "").Assets; got != "" {
		t.Errorf("Assets = %q, want empty (a project may have no frontend)", got)
	}
}

func TestLoadSiteFile_readsTheLayoutKeys(t *testing.T) {
	content := t.TempDir()

	if err := os.WriteFile(filepath.Join(content, "site.toml"), layoutFixture, 0o600); err != nil {
		t.Fatalf("write site.toml: %v", err)
	}

	sf, err := sitecfg.LoadSiteFile(content)
	if err != nil {
		t.Fatalf("LoadSiteFile: %v", err)
	}

	if sf == nil || sf.Theme != "../brand" || sf.Assets != "../bundle" || sf.AssetPrefix != "/static/" {
		t.Fatalf("site.toml layout keys = %+v, want theme ../brand, assets ../bundle, asset_prefix /static/", sf)
	}

	if got := sitecfg.ResolveAssetPrefix(sf, ""); got != "/static/" {
		t.Errorf("ResolveAssetPrefix(site.toml) = %q, want /static/", got)
	}

	if got := sitecfg.ResolveAssetPrefix(sf, "media"); got != "/media/" {
		t.Errorf("ResolveAssetPrefix(override) = %q, want /media/", got)
	}

	if got := sitecfg.ResolveAssetPrefix(nil, ""); got != asset.DefaultPrefix {
		t.Errorf("ResolveAssetPrefix(nil) = %q, want %q", got, asset.DefaultPrefix)
	}

	redirects := sitecfg.ResolveRedirects(sf)
	wantRedirects := []site.Redirect{
		{From: "/old-guides", To: "/guides/"},
		{From: "/legacy/install", To: "/guides/install"},
	}
	if len(redirects) != len(wantRedirects) {
		t.Fatalf("ResolveRedirects = %+v, want %+v", redirects, wantRedirects)
	}

	for i := range wantRedirects {
		if redirects[i] != wantRedirects[i] {
			t.Errorf("ResolveRedirects[%d] = %+v, want %+v", i, redirects[i], wantRedirects[i])
		}
	}

	// Paths in site.toml are relative to the content directory, so they
	// resolve beside it rather than against the working directory.
	parent := filepath.Dir(content)

	brand := mkdirs(t, filepath.Join(parent, "brand"))
	bundle := mkdirs(t, filepath.Join(parent, "bundle"))

	layout := sitecfg.ResolveLayout(content, sf, "", "")

	if layout.Theme != brand {
		t.Errorf("Theme = %q, want %q", layout.Theme, brand)
	}

	if layout.Assets != bundle {
		t.Errorf("Assets = %q, want %q", layout.Assets, bundle)
	}
}

func TestValidateAssetPrefix_acceptsCleanPathsAndRejectsUnsafeOnes(t *testing.T) {
	cases := []struct {
		prefix string
		ok     bool
	}{
		{"/assets/", true},
		{"static", true},
		{"/static/v1/", true},
		{"/", false},
		{"../outside/", false},
		{"/../outside/", false},
		{"/a/../b/", false},
		{"/a//b/", false},
		{`/a\b/`, false},
	}

	for _, tc := range cases {
		err := sitecfg.ValidateAssetPrefix(tc.prefix)
		if (err == nil) != tc.ok {
			t.Errorf("ValidateAssetPrefix(%q) err = %v, want ok=%t", tc.prefix, err, tc.ok)
		}
	}
}

func TestLoadAssets_prefersTheProjectFrontendOverThemeAssets(t *testing.T) {
	frontend := t.TempDir()

	for name, body := range map[string]string{
		"shared.css": "/* project copy */",
		"app.css":    "/* project only */",
	} {
		if err := os.WriteFile(filepath.Join(frontend, name), []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	brand := theme.FromFS(fstest.MapFS{}, fstest.MapFS{
		"shared.css": {Data: []byte("/* theme copy */")},
		"theme.css":  {Data: []byte("/* theme only */")},
	})

	assets, err := sitecfg.LoadAssets(brand, false, frontend, "")
	if err != nil {
		t.Fatalf("LoadAssets: %v", err)
	}

	// The project frontend is the primary layer: a same-named file is the
	// project's, and theme-only files still fall through.
	if got := getAsset(t, assets, "/assets/shared.css"); got != "/* project copy */" {
		t.Errorf("GET shared.css = %q, want the project copy", got)
	}

	if got := getAsset(t, assets, "/assets/theme.css"); got != "/* theme only */" {
		t.Errorf("GET theme.css = %q, want the theme fallback", got)
	}

	if got := getAsset(t, assets, "/assets/app.css"); got != "/* project only */" {
		t.Errorf("GET app.css = %q, want the project-only file", got)
	}
}

func TestLoadAssets_servesTheThemeAloneWhenTheProjectHasNoFrontend(t *testing.T) {
	brand := theme.FromFS(fstest.MapFS{}, fstest.MapFS{
		"theme.css": {Data: []byte("/* theme only */")},
	})

	assets, err := sitecfg.LoadAssets(brand, false, "", "")
	if err != nil {
		t.Fatalf("LoadAssets: %v", err)
	}

	if got := getAsset(t, assets, "/assets/theme.css"); got != "/* theme only */" {
		t.Errorf("GET theme.css = %q, want the theme copy", got)
	}
}

func TestLoadAssets_servesUnderTheConfiguredPrefix(t *testing.T) {
	brand := theme.FromFS(fstest.MapFS{}, fstest.MapFS{
		"theme.css": {Data: []byte("/* theme only */")},
	})

	assets, err := sitecfg.LoadAssets(brand, false, "", "/static/")
	if err != nil {
		t.Fatalf("LoadAssets: %v", err)
	}

	if got := getAsset(t, assets, "/static/theme.css"); got != "/* theme only */" {
		t.Errorf("GET /static/theme.css = %q, want the theme copy", got)
	}

	if assets.Prefix() != "/static/" {
		t.Errorf("Prefix() = %q, want /static/", assets.Prefix())
	}
}

func TestLoadAssets_returnsNilWhenNeitherLayerExists(t *testing.T) {
	assets, err := sitecfg.LoadAssets(theme.FromFS(fstest.MapFS{}, nil), false, "", "")
	if err != nil {
		t.Fatalf("LoadAssets: %v", err)
	}

	if assets != nil {
		t.Errorf("LoadAssets without theme or frontend assets = %v, want nil", assets)
	}
}

type resolveAssetsCase struct {
	name               string
	brand              theme.Theme
	explicit           *asset.Assets
	frontend           string
	prefix             string
	wantPrefix         string
	wantNil            bool
	wantAssets         map[string]string
	wantNotFound       []string
	checkDefaultPrefix bool
}

func TestResolveAssets_precedenceAndPrefix(t *testing.T) {
	brand := theme.FromFS(fstest.MapFS{}, fstest.MapFS{
		"shared.css": {Data: []byte("/* theme shared */")},
		"theme.css":  {Data: []byte("/* theme only */")},
	})

	frontend := mkdirs(t, filepath.Join(t.TempDir(), "frontend"))
	if err := os.WriteFile(filepath.Join(frontend, "shared.css"), []byte("/* project shared */"), 0o600); err != nil {
		t.Fatalf("write frontend shared.css: %v", err)
	}

	if err := os.WriteFile(filepath.Join(frontend, "front.css"), []byte("/* project only */"), 0o600); err != nil {
		t.Fatalf("write frontend front.css: %v", err)
	}

	explicit, err := asset.New(asset.Options{
		Source: asset.FromFS(fstest.MapFS{"shared.css": {Data: []byte("/* explicit shared */")}}),
		Prefix: "/set/",
	})
	if err != nil {
		t.Fatalf("asset.New: %v", err)
	}

	cases := []resolveAssetsCase{
		{
			name:       "explicit set wins and its prefix beats the explicit prefix",
			brand:      brand,
			explicit:   explicit,
			frontend:   frontend,
			prefix:     "/explicit/",
			wantPrefix: "/set/",
			wantAssets: map[string]string{
				"/set/shared.css": "/* explicit shared */",
				"/set/theme.css":  "/* theme only */",
			},
			wantNotFound: []string{"/set/front.css"},
		},
		{
			name:       "project frontend overrides theme and explicit prefix applies",
			brand:      brand,
			frontend:   frontend,
			prefix:     "/explicit/",
			wantPrefix: "/explicit/",
			wantAssets: map[string]string{
				"/explicit/shared.css": "/* project shared */",
				"/explicit/theme.css":  "/* theme only */",
				"/explicit/front.css":  "/* project only */",
			},
		},
		{
			name:       "theme alone gets the explicit prefix",
			brand:      brand,
			prefix:     "/custom/",
			wantPrefix: "/custom/",
			wantAssets: map[string]string{
				"/custom/theme.css": "/* theme only */",
			},
		},
		{
			name:               "no layers still resolves the prefix",
			prefix:             "/custom/",
			wantPrefix:         "/custom/",
			wantNil:            true,
			checkDefaultPrefix: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runResolveAssetsCase(t, tc)
		})
	}
}

func runResolveAssetsCase(t *testing.T, tc resolveAssetsCase) {
	t.Helper()

	set, prefix, err := sitecfg.ResolveAssets(tc.brand, tc.explicit, tc.frontend, tc.prefix)
	if err != nil {
		t.Fatalf("ResolveAssets: %v", err)
	}

	if tc.wantNil && set != nil {
		t.Errorf("set = %v, want nil without assets", set)
	}

	if prefix != tc.wantPrefix {
		t.Errorf("prefix = %q, want %q", prefix, tc.wantPrefix)
	}

	for path, want := range tc.wantAssets {
		if got := getAsset(t, set, path); got != want {
			t.Errorf("GET %s = %q, want %q", path, got, want)
		}
	}

	for _, path := range tc.wantNotFound {
		rec := httptest.NewRecorder()
		set.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 (frontend ignored when explicit set exists)", path, rec.Code)
		}
	}

	if tc.checkDefaultPrefix {
		_, defaultPrefix, err := sitecfg.ResolveAssets(nil, nil, "", "")
		if err != nil {
			t.Fatalf("ResolveAssets default prefix: %v", err)
		}

		if defaultPrefix != asset.DefaultPrefix {
			t.Errorf("default prefix = %q, want %q", defaultPrefix, asset.DefaultPrefix)
		}
	}
}

// getAsset serves path through the set's handler and returns the body.
func getAsset(t *testing.T, assets *asset.Assets, path string) string {
	t.Helper()

	rec := httptest.NewRecorder()
	assets.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", path, rec.Code)
	}

	return rec.Body.String()
}

func TestLoadAssets_rejectsAPathThatIsNotADirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.css")

	if err := os.WriteFile(file, []byte("body{color:#111}\n"), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}

	if _, err := sitecfg.LoadAssets(nil, false, file, ""); err == nil || !strings.Contains(err.Error(), "frontend directory") {
		t.Fatalf("LoadAssets(%q) = %v, want a not-a-directory error", file, err)
	}
}

func TestResolveAPISpec_resolvesALocalJSONSpecFromDisk(t *testing.T) {
	jsonSpec := apiFixture(t, "openapi.json")
	content := t.TempDir()
	writeSiteFixture(t, content, "local.toml")

	if err := os.WriteFile(filepath.Join(content, "openapi.json"), jsonSpec, 0o600); err != nil {
		t.Fatalf("write spec: %v", err)
	}

	sf, err := sitecfg.LoadSiteFile(content)
	if err != nil {
		t.Fatalf("LoadSiteFile: %v", err)
	}

	api, err := sitecfg.ResolveAPISpec(os.DirFS(content), content, sf.API.Spec)
	if err != nil {
		t.Fatalf("ResolveAPISpec: %v", err)
	}

	if !api.Enabled() || api.SpecURL != "/api/openapi.json" || api.SpecName != "openapi.json" {
		t.Errorf("API = %+v, want enabled local /api/openapi.json", api)
	}

	if !bytes.Equal(api.Spec, jsonSpec) {
		t.Errorf("Spec bytes = %q, want fixture spec", api.Spec)
	}
}

func TestResolveAPISpec_resolvesALocalJSONSpecFromFS(t *testing.T) {
	jsonSpec := apiFixture(t, "openapi.json")
	source := fstest.MapFS{
		"site.toml":    {Data: apiFixture(t, "local.toml")},
		"openapi.json": {Data: jsonSpec},
	}

	sf, err := sitecfg.LoadSiteFileFS(source)
	if err != nil {
		t.Fatalf("LoadSiteFileFS: %v", err)
	}

	api, err := sitecfg.ResolveAPISpec(source, "", sf.API.Spec)
	if err != nil {
		t.Fatalf("ResolveAPISpec: %v", err)
	}

	if !api.Enabled() || api.SpecURL != "/api/openapi.json" || !bytes.Equal(api.Spec, jsonSpec) {
		t.Errorf("API from FS = %+v, want local JSON spec", api)
	}
}

func TestResolveAPISpec_resolvesALocalYAMLSiblingSpec(t *testing.T) {
	root := t.TempDir()
	content := filepath.Join(root, "content")
	shared := filepath.Join(root, "shared")
	mkdirs(t, content, shared)

	writeSiteFixture(t, content, "sibling.toml")

	yamlSpec := apiFixture(t, "shared/openapi.yaml")
	if err := os.WriteFile(filepath.Join(shared, "openapi.yaml"), yamlSpec, 0o600); err != nil {
		t.Fatalf("write yaml spec: %v", err)
	}

	sf, err := sitecfg.LoadSiteFile(content)
	if err != nil {
		t.Fatalf("LoadSiteFile: %v", err)
	}

	api, err := sitecfg.ResolveAPISpec(os.DirFS(content), content, sf.API.Spec)
	if err != nil {
		t.Fatalf("ResolveAPISpec: %v", err)
	}

	if api.SpecURL != "/api/openapi.yaml" || api.SpecName != "openapi.yaml" || !bytes.Equal(api.Spec, yamlSpec) {
		t.Errorf("API = %+v, want local YAML artifact /api/openapi.yaml", api)
	}
}

func TestResolveAPISpec_unsetSpecDisablesTheAPIPage(t *testing.T) {
	api, err := sitecfg.ResolveAPISpec(nil, "", "")
	if err != nil {
		t.Fatalf("ResolveAPISpec empty: %v", err)
	}

	if api.Enabled() || api.SpecURL != "" || api.Spec != nil {
		t.Errorf("API unset = %+v, want disabled zero value", api)
	}
}

func TestResolveAPISpec_treatsHTTPSourceAsRemoteURL(t *testing.T) {
	content := t.TempDir()
	writeSiteFixture(t, content, "remote.toml")

	sf, err := sitecfg.LoadSiteFile(content)
	if err != nil {
		t.Fatalf("LoadSiteFile: %v", err)
	}

	api, err := sitecfg.ResolveAPISpec(os.DirFS(content), content, sf.API.Spec)
	if err != nil {
		t.Fatalf("ResolveAPISpec: %v", err)
	}

	if !api.Enabled() || api.SpecURL != "https://api.example.com/openapi.json" {
		t.Errorf("API = %+v, want remote URL spec", api)
	}

	if api.Spec != nil || api.SpecName != "" {
		t.Errorf("API remote local artifact = %q/%q, want none", api.SpecName, api.Spec)
	}
}

func TestResolveAPISpec_rejectsMissingEmptyAndUnsupportedSources(t *testing.T) {
	t.Run("missing local file", func(t *testing.T) {
		content := t.TempDir()
		writeSiteFixture(t, content, "local.toml")

		_, err := sitecfg.ResolveAPISpec(os.DirFS(content), content, "openapi.json")
		if err == nil || !strings.Contains(err.Error(), "openapi.json") {
			t.Fatalf("ResolveAPISpec missing = %v, want an error naming openapi.json", err)
		}
	})

	t.Run("empty local file", func(t *testing.T) {
		content := t.TempDir()
		empty := apiFixture(t, "empty.json")

		if err := os.WriteFile(filepath.Join(content, "openapi.json"), empty, 0o600); err != nil {
			t.Fatalf("write empty spec: %v", err)
		}

		_, err := sitecfg.ResolveAPISpec(os.DirFS(content), content, "openapi.json")
		if err == nil || !strings.Contains(err.Error(), "empty") {
			t.Fatalf("ResolveAPISpec empty = %v, want an empty-spec error", err)
		}
	})

	t.Run("unsupported URL scheme", func(t *testing.T) {
		content := t.TempDir()
		writeSiteFixture(t, content, "unsupported.toml")

		sf, err := sitecfg.LoadSiteFile(content)
		if err != nil {
			t.Fatalf("LoadSiteFile: %v", err)
		}

		_, err = sitecfg.ResolveAPISpec(os.DirFS(content), content, sf.API.Spec)
		if err == nil || !strings.Contains(err.Error(), "http(s)") {
			t.Fatalf("ResolveAPISpec unsupported = %v, want an http(s)-only error", err)
		}
	})
}

// writeSiteFixture copies one embedded API site.toml fixture into dir.
func writeSiteFixture(t *testing.T, dir, name string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, "site.toml"), apiFixture(t, name), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestMarkdownPipeline_usesSharedViewDefaultsAndAppliesSiteTomlOverrides(t *testing.T) {
	defaults := view.DefaultMarkdown()

	got := sitecfg.MarkdownPipeline(nil)
	if got.GFM != defaults.GFM || got.Footnotes != defaults.Footnotes ||
		got.DefinitionList != defaults.DefinitionList || got.Typographer != defaults.Typographer ||
		got.Linkify != defaults.Linkify || got.Highlight != defaults.Highlight ||
		got.Unsafe != defaults.Unsafe || got.WithAttribute != defaults.WithAttribute {
		t.Errorf("MarkdownPipeline(nil) = %+v, want shared view defaults %+v", got, defaults)
	}

	empty := sitecfg.MarkdownPipeline(&sitecfg.SiteFile{})
	if empty.GFM != defaults.GFM || empty.Footnotes != defaults.Footnotes ||
		empty.Typographer != defaults.Typographer || empty.Linkify != defaults.Linkify ||
		empty.Highlight != defaults.Highlight || empty.DefinitionList || empty.Unsafe {
		t.Errorf("MarkdownPipeline(empty) = %+v, want shared view defaults %+v", empty, defaults)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.toml"), markdownFixture, 0o600); err != nil {
		t.Fatalf("write site.toml: %v", err)
	}

	sf, err := sitecfg.LoadSiteFile(dir)
	if err != nil {
		t.Fatalf("LoadSiteFile: %v", err)
	}

	overridden := sitecfg.MarkdownPipeline(sf)
	if overridden.GFM || overridden.Footnotes || overridden.Typographer ||
		overridden.Linkify || overridden.Highlight || !overridden.DefinitionList || !overridden.Unsafe {
		t.Errorf("MarkdownPipeline(overrides) = %+v, want every site.toml key applied", overridden)
	}
}
