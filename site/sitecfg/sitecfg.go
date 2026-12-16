// Package sitecfg holds the config shared by the docs pipeline: section
// discovery from a content tree, the theme/assets layout and asset URL prefix
// resolution, the optional API docs spec source, the generated site/server TOML
// namespaces, and display-name humanization. ResolveProfile builds the complete unified docs profile —
// content source, site.toml overrides, theme, assets, Markdown options, hook
// registry and Lua blocks/scripts — so static export, live preview, and the
// CLI cannot drift.
//
// It is the one place `hex gen docs` (the static artifact) and
// `hex gen docs --serve` (the live preview) resolve a documentation project's
// layout, so a project that previews correctly also builds correctly.
package sitecfg

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/theme"
	"github.com/jordanbrauer/hex/view"
)

// DiscoverSections derives sections from a content tree's first-level
// directories. Files at the root belong to no section.
func DiscoverSections(source fs.FS) ([]site.Section, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}

	var sections []site.Section

	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue
		}

		sections = append(sections, site.Section{
			Name:   e.Name(),
			Prefix: "/" + e.Name() + "/",
			Title:  Humanize(e.Name()),
		})
	}

	return sections, nil
}

// SiteConfig renders the generated site config namespace.
func SiteConfig(title string, dev bool, sections []site.Section) string {
	var b strings.Builder

	fmt.Fprintf(&b, "title = %s\n", TomlString(title))
	b.WriteString("description = \"\"\n\n")
	b.WriteString("[theme]\n")
	fmt.Fprintf(&b, "dev = %t\n", dev)

	for _, s := range sections {
		b.WriteString("\n[[sections]]\n")
		fmt.Fprintf(&b, "name = %s\n", TomlString(s.Name))
		fmt.Fprintf(&b, "prefix = %s\n", TomlString(s.Prefix))
		fmt.Fprintf(&b, "title = %s\n", TomlString(s.Title))
	}

	return b.String()
}

// ServerConfig renders the generated server config namespace.
func ServerConfig(addr string) string {
	return fmt.Sprintf("address = %s\n", TomlString(addr))
}

// TomlString quotes a TOML basic string, stripping characters that would
// need escapes the generator does not emit.
func TomlString(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '"' || r == '\n' || r == '\r' || r == '\\' || r == '\t' {
			return -1
		}

		return r
	}, s)

	return `"` + s + `"`
}

// acronyms keep their casing when a directory name is humanized, so hex's
// own docs tree reads "ADR", "MCP", and "CLI" rather than "Adr", "Mcp".
var acronyms = map[string]string{
	"adr": "ADR", "api": "API", "cli": "CLI", "http": "HTTP", "id": "ID",
	"json": "JSON", "lua": "Lua", "mcp": "MCP", "sql": "SQL", "tui": "TUI",
	"ui": "UI", "url": "URL", "yml": "YAML", "yaml": "YAML", "toml": "TOML",
}

// Humanize turns a path segment into a display label.
func Humanize(s string) string {
	s = strings.NewReplacer("-", " ", "_", " ").Replace(strings.TrimSpace(s))

	if s == "" {
		return s
	}

	if a, ok := acronyms[strings.ToLower(s)]; ok {
		return a
	}

	r := []rune(s)
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]

	return string(r)
}

// SiteFile is a content directory's optional site.toml: site identity,
// explicit sections, and the project's own layout. Flags and auto-discovery
// cover the zero-config case; this file is how a content tree carries its own
// structure.
type SiteFile struct {
	Title       string `toml:"title"`
	Description string `toml:"description"`
	GitHubURL   string `toml:"github_url"`

	// Theme and Assets are the directories the site renders through and
	// serves under the site's asset prefix (default /assets/), relative to
	// the content directory. They sit above the conventional sibling layout
	// and below the --theme and --assets flags: see ResolveLayout.
	Theme  string `toml:"theme"`
	Assets string `toml:"assets"`

	// AssetPrefix is the URL prefix theme files and the built frontend are
	// served and exported under. Empty defaults to asset.DefaultPrefix
	// ("/assets/"). Serve, export, and redirect validation share it, so a
	// custom prefix reserves the matching route tree and artifact directory.
	// It must be a clean non-root URL path (see ValidateAssetPrefix).
	AssetPrefix string `toml:"asset_prefix"`

	Sections []struct {
		Name   string `toml:"name"`
		Prefix string `toml:"prefix"`
		Title  string `toml:"title"`
	} `toml:"sections"`

	// Redirects are explicit permanent redirects for moves that cannot live
	// on the target entry, such as a section landing or generated page.
	Redirects []struct {
		From string `toml:"from"`
		To   string `toml:"to"`
	} `toml:"redirects"`

	// API declares the optional API docs page. Spec is a local path relative
	// to the content tree or an http(s) URL pointing at an OpenAPI document;
	// empty disables the page and hides the theme's API tab.
	API struct {
		Spec string `toml:"spec"`
	} `toml:"api"`

	Search struct {
		IndexBudget int `toml:"index_budget"`
	} `toml:"search"`

	Markdown struct {
		GFM            *bool `toml:"gfm"`
		Footnotes      *bool `toml:"footnotes"`
		DefinitionList bool  `toml:"definition_list"`
		Typographer    *bool `toml:"typographer"`
		Linkify        *bool `toml:"linkify"`
		Highlight      *bool `toml:"highlight"`
		Unsafe         bool  `toml:"unsafe"`
	} `toml:"markdown"`
}

// LoadSiteFile reads <dir>/site.toml when present. A missing file is not an
// error: discovery defaults apply.
func LoadSiteFile(dir string) (*SiteFile, error) {
	path := filepath.Join(dir, "site.toml")

	data, err := os.ReadFile(path) //nolint:gosec // G304: dir is the caller-provided site content directory
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil //nolint:nilerr // optional file
		}

		return nil, fmt.Errorf("site: read %s: %w", path, err)
	}

	return parseSiteFile(data, path)
}

// LoadSiteFileFS reads an optional site.toml from source. It is the fs.FS
// equivalent of LoadSiteFile for profile callers that supply an embedded or
// virtual content tree; a missing file is not an error.
func LoadSiteFileFS(source fs.FS) (*SiteFile, error) {
	if source == nil {
		return nil, nil
	}

	data, err := fs.ReadFile(source, "site.toml")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil //nolint:nilerr // optional file
		}

		return nil, fmt.Errorf("site: read site.toml: %w", err)
	}

	return parseSiteFile(data, "site.toml")
}

// parseSiteFile decodes one site.toml body, naming path in errors.
func parseSiteFile(data []byte, path string) (*SiteFile, error) {
	var sf SiteFile
	if err := toml.Unmarshal(data, &sf); err != nil {
		return nil, fmt.Errorf("site: parse %s: %w", path, err)
	}

	return &sf, nil
}

// ResolveAPISpec resolves a configured OpenAPI spec source into the API
// configuration `site.Build` and the renderer consume. An empty spec disables
// the API page. An http(s) URL is loaded directly by the browser and carries
// no local artifact bytes; any other value is a local file path resolved
// relative to the content source or directory and exposed as an exported and
// served artifact under site.APISlug (site.APISlug/openapi.json or
// site.APISlug/openapi.yaml).
func ResolveAPISpec(source fs.FS, dir, spec string) (site.API, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return site.API{}, nil
	}

	if isRemoteSpec(spec) {
		u, err := url.Parse(spec)
		if err != nil || u.Host == "" {
			return site.API{}, fmt.Errorf("site: api spec %q is not a valid http(s) URL", spec)
		}

		return site.API{SpecURL: spec}, nil
	}

	if strings.Contains(spec, "://") {
		return site.API{}, fmt.Errorf("site: api spec %q: only local files and http(s) URLs are supported", spec)
	}

	data, err := readLocalSpec(source, dir, spec)
	if err != nil {
		return site.API{}, err
	}

	name := specFilename(spec)

	return site.API{
		SpecURL:  site.APISlug + "/" + name,
		Spec:     data,
		SpecName: name,
	}, nil
}

// isRemoteSpec reports whether spec is an http(s) URL the browser loads
// directly.
func isRemoteSpec(spec string) bool {
	lower := strings.ToLower(spec)

	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// specFilename maps a local spec path to the stable artifact filename under
// site.APISlug, preserving the YAML/JSON distinction.
func specFilename(spec string) string {
	switch strings.ToLower(path.Ext(filepath.ToSlash(spec))) {
	case ".yaml", ".yml":
		return "openapi.yaml"
	default:
		return "openapi.json"
	}
}

// readLocalSpec reads a local OpenAPI document from the content source FS or,
// for paths the FS cannot represent (a content-relative sibling such as
// "../openapi.json"), from the content directory on disk.
func readLocalSpec(source fs.FS, dir, spec string) ([]byte, error) {
	var candidates []string

	if source != nil {
		clean := path.Clean(filepath.ToSlash(spec))
		if !path.IsAbs(clean) && clean != ".." && !strings.HasPrefix(clean, "../") {
			data, err := fs.ReadFile(source, clean)
			if err == nil {
				return nonEmptySpec(spec, data)
			}

			if !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("site: read api spec %q: %w", clean, err)
			}

			candidates = append(candidates, clean)
		}
	}

	if dir != "" {
		p := fromContentDir(dir, spec)
		data, err := os.ReadFile(p) //nolint:gosec // G304: spec is the site author's configured OpenAPI source path
		if err == nil {
			return nonEmptySpec(spec, data)
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("site: read api spec %s: %w", p, err)
		}

		candidates = append(candidates, p)
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("site: api spec %q cannot be resolved without a content source or directory", spec)
	}

	return nil, fmt.Errorf("site: api spec %q not found (tried %s)", spec, strings.Join(candidates, ", "))
}

// nonEmptySpec rejects an empty OpenAPI document at resolve time rather than
// emitting an unusable artifact.
func nonEmptySpec(spec string, data []byte) ([]byte, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, fmt.Errorf("site: api spec %q is empty", spec)
	}

	return data, nil
}

// ResolveSections returns the file's explicit sections when it has them,
// else the discovered ones.
func ResolveSections(sf *SiteFile, source fs.FS) ([]site.Section, error) {
	if sf != nil && len(sf.Sections) > 0 {
		out := make([]site.Section, 0, len(sf.Sections))
		for _, s := range sf.Sections {
			out = append(out, site.Section{Name: s.Name, Prefix: s.Prefix, Title: s.Title})
		}

		return out, nil
	}

	return DiscoverSections(source)
}

// ResolveRedirects converts the file's [[redirects]] declarations into the
// engine's site.Redirect form. Validation and normalization happen in
// site.Build, so configured redirects go through the same checks as frontmatter
// and programmatic declarations.
func ResolveRedirects(sf *SiteFile) []site.Redirect {
	if sf == nil || len(sf.Redirects) == 0 {
		return nil
	}

	out := make([]site.Redirect, 0, len(sf.Redirects))
	for _, r := range sf.Redirects {
		out = append(out, site.Redirect{From: r.From, To: r.To})
	}

	return out
}

// ResolveAssetPrefix returns the normalized asset URL prefix from the explicit
// override when set, else the content site.toml's asset_prefix key, else
// asset.DefaultPrefix ("/assets/"). Prefix normalization and the default stay
// owned by hex/asset.
func ResolveAssetPrefix(sf *SiteFile, override string) string {
	switch {
	case override != "":
		return asset.ResolvePrefix(nil, override)
	case sf != nil && sf.AssetPrefix != "":
		return asset.ResolvePrefix(nil, sf.AssetPrefix)
	default:
		return asset.ResolvePrefix(nil, "")
	}
}

// ValidateAssetPrefix rejects an asset URL prefix that cannot be mapped safely
// to a directory below an export output root: the prefix must name a non-root
// path with no empty, "." or ".." segments and no backslashes.
func ValidateAssetPrefix(prefix string) error {
	prefix = asset.NormalizePrefix(prefix)
	rel := strings.TrimSuffix(strings.TrimPrefix(prefix, "/"), "/")

	if rel == "" {
		return fmt.Errorf("asset prefix %q must name a directory below the output root", prefix)
	}

	if strings.ContainsAny(rel, "\\\x00") {
		return fmt.Errorf("asset prefix %q must be a clean URL path", prefix)
	}

	cleaned := path.Clean(rel)
	if cleaned != rel || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return fmt.Errorf("asset prefix %q must be a clean URL path with no \".\" or \"..\" segments", prefix)
	}

	return nil
}

// Layout is a content tree's resolved theme and assets directories, in the
// form the docs pipeline uses them.
type Layout struct {
	// Theme is the directory the site renders through. Always set; a
	// layout that resolves nothing names the conventional <dir>/theme path
	// so the loader's error points at it.
	Theme string

	// Assets is the built frontend directory served under the site's asset
	// prefix (default /assets/), or "" when the project has none.
	Assets string
}

// ResolveLayout resolves a content tree's theme and assets directories from
// the explicit flags, the content site.toml, and the conventional sibling
// layout — in that order of precedence. Every site command goes through here,
// so they can never disagree about what a project's layout is.
//
// A set flag always wins and is returned verbatim: an explicit path is the
// loader's to validate, so a typo is a clear error rather than a silent
// fallback to some sibling directory.
//
// site.toml's theme and assets keys follow, resolved relative to contentDir
// (not the process working directory). The sibling layout is the last
// resort: <content>/theme then <content>/../theme for the theme,
// <content>/../public then <content>/public for assets. Only directories
// that exist win at those two steps, so an unbuilt frontend (vite output
// that is not committed) is skipped instead of failing the run.
//
// When no theme resolves at all, Layout.Theme names <content>/theme so the
// error stays the conventional one. Assets are optional: a project with no
// built frontend gets Layout.Assets == "".
func ResolveLayout(contentDir string, sf *SiteFile, themeFlag, assetsFlag string) Layout {
	var layout Layout

	layout.Theme = themeFlag
	if layout.Theme == "" && sf != nil {
		layout.Theme = firstDir(fromContentDir(contentDir, sf.Theme))
	}

	if layout.Theme == "" {
		layout.Theme = firstDir(
			filepath.Join(contentDir, "theme"),
			filepath.Join(contentDir, "..", "theme"),
		)
	}

	if layout.Theme == "" {
		layout.Theme = filepath.Join(contentDir, "theme")
	}

	layout.Assets = assetsFlag
	if layout.Assets == "" && sf != nil {
		layout.Assets = firstDir(fromContentDir(contentDir, sf.Assets))
	}

	if layout.Assets == "" {
		layout.Assets = firstDir(
			filepath.Join(contentDir, "..", "public"),
			filepath.Join(contentDir, "public"),
		)
	}

	return layout
}

// fromContentDir resolves a site.toml layout path against the content
// directory. Absolute paths are taken as given; relative ones are relative to
// the content tree, so a site.toml never depends on where hex was invoked.
func fromContentDir(contentDir, dir string) string {
	if dir == "" {
		return ""
	}

	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}

	return filepath.Join(contentDir, dir)
}

// firstDir returns the first candidate naming an existing directory, or ""
// when none does. Empty candidates (an absent layout path) are skipped.
func firstDir(candidates ...string) string {
	for _, dir := range candidates {
		if dir == "" {
			continue
		}

		info, err := os.Stat(dir)
		if err == nil && info.IsDir() {
			return dir
		}
	}

	return ""
}

// LoadTheme loads the theme at dir (see ResolveLayout for how it was chosen).
// The engine ships no theme, so the project must supply one.
func LoadTheme(dir string) (theme.Theme, error) {
	th, err := theme.FromDirectory(os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("site: theme %q (pass --theme, set theme in site.toml, or add a theme/ dir next to your content): %w", dir, err)
	}

	return th, nil
}

// ResolveAssets resolves the effective asset set and URL prefix in precedence
// order: an explicit set (or a project frontend directory when explicit is
// nil), then the theme's own assets as the fallback layer, so a project file
// overrides a same-named theme asset. The resolved set's prefix wins over
// explicitPrefix, which wins over asset.DefaultPrefix. A nil set means neither
// layer exists. A frontend directory is ignored when an explicit set is
// already supplied, because the explicit set is authoritative.
func ResolveAssets(th theme.Theme, explicit *asset.Assets, frontendDir, explicitPrefix string) (*asset.Assets, string, error) {
	set := explicit

	if set == nil && frontendDir != "" {
		frontend, err := frontendSource(frontendDir)
		if err != nil {
			return nil, "", err
		}

		if frontend != nil {
			built, err := asset.New(asset.Options{Source: frontend, Prefix: asset.ResolvePrefix(nil, explicitPrefix)})
			if err != nil {
				return nil, "", err
			}

			set = built
		}
	}

	var themeAssets fs.FS
	if th != nil {
		themeAssets = th.Assets()
	}

	if themeAssets != nil {
		fallback := asset.FromFS(themeAssets)

		if set == nil {
			built, err := asset.New(asset.Options{Source: fallback, Prefix: asset.ResolvePrefix(nil, explicitPrefix)})
			if err != nil {
				return nil, "", fmt.Errorf("theme assets: %w", err)
			}

			set = built
		} else {
			set = set.WithFallback(fallback)
		}
	}

	return set, asset.ResolvePrefix(set, explicitPrefix), nil
}

// LoadAssets wraps the theme's static assets, plus an optional project
// frontend build directory (see ResolveLayout), in a hex/asset set for
// serving under assetPrefix (normalized; empty uses asset.DefaultPrefix). It is
// the declared-directory half of ResolveAssets and returns nil when neither
// layer exists (no handler mounted).
func LoadAssets(th theme.Theme, dev bool, frontendDir, assetPrefix string) (*asset.Assets, error) {
	// Theme and built-frontend files are served under their plain names today
	// (no content hash), so they must always revalidate — an immutable
	// year-long cache would pin a stale stylesheet after any edit. Immutable
	// caching belongs to hashed filenames; that is tracked separately.
	_ = dev

	set, _, err := ResolveAssets(th, nil, frontendDir, assetPrefix)

	return set, err
}

// frontendSource adapts a project frontend directory to an asset Source. An
// empty directory means the project has no built frontend; a path that exists
// but is not a directory is an error rather than a silent fallback.
func frontendSource(dir string) (asset.Source, error) {
	if dir == "" {
		return nil, nil
	}

	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("site: frontend directory %q: %w", dir, err)
	}

	if !info.IsDir() {
		return nil, fmt.Errorf("site: frontend directory %q: not a directory", dir)
	}

	return asset.FromFS(os.DirFS(dir)), nil
}

// MarkdownPipeline resolves the docs markdown pipeline for a content tree from
// view.DefaultMarkdown, overridden by [markdown] keys in site.toml. The
// zero-config result is the shared settled view defaults, so the docs profile
// and view pages agree on GFM, footnotes, typographer, linkify, class-based
// highlighting, unsafe and definition-list defaults.
func MarkdownPipeline(sf *SiteFile) view.Markdown {
	md := view.DefaultMarkdown()
	if sf == nil {
		return md
	}

	if sf.Markdown.GFM != nil {
		md.GFM = *sf.Markdown.GFM
	}

	if sf.Markdown.Footnotes != nil {
		md.Footnotes = *sf.Markdown.Footnotes
	}

	if sf.Markdown.Typographer != nil {
		md.Typographer = *sf.Markdown.Typographer
	}

	if sf.Markdown.Linkify != nil {
		md.Linkify = *sf.Markdown.Linkify
	}

	if sf.Markdown.Highlight != nil {
		md.Highlight = *sf.Markdown.Highlight
	}

	md.DefinitionList = sf.Markdown.DefinitionList
	md.Unsafe = sf.Markdown.Unsafe

	return md
}
