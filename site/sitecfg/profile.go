package sitecfg

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/yuin/goldmark"

	"github.com/jordanbrauer/hex/asset"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/hooks"
	"github.com/jordanbrauer/hex/site/lua"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/theme"
	"github.com/jordanbrauer/hex/view"
)

// ProfileOptions configures ResolveProfile: the docs source, layout
// overrides, and optional explicit hook/block/script wiring. The docs
// pipeline is path-agnostic: any content directory or fs.FS, theme, asset
// directory, script source, and output path is accepted.
type ProfileOptions struct {
	// Dir is the content tree directory. Empty is valid only with Source.
	Dir string

	// Source, when set, is the content filesystem to load pages and
	// site.toml from instead of os.DirFS(Dir). Dir may still be set to
	// resolve relative layout paths and to humanize the fallback title.
	Source fs.FS

	// Title overrides the site title (site.toml's title is the fallback,
	// then the humanized directory name, or "Docs" for a Source-only build).
	Title string

	// ThemeDir is the theme directory. Defaults through ResolveLayout:
	// site.toml's theme key, then <Dir>/theme, then <Dir>/../theme.
	ThemeDir string

	// AssetsDir, when set, is the project frontend directory. Defaults
	// through ResolveLayout: site.toml's assets key, then <Dir>/../public,
	// then <Dir>/public.
	AssetsDir string

	// AssetPrefix overrides the URL prefix assets are served or exported
	// under. Empty uses site.toml's asset_prefix, then asset.DefaultPrefix.
	AssetPrefix string

	// Redirects declares permanent redirects in code, alongside the
	// content tree's site.toml [[redirects]] declarations and per-entry
	// redirect_from frontmatter.
	Redirects []site.Redirect

	// Hooks is the optional hook registry the profile builds through.
	// Nil creates a fresh registry; scripts loaded from Scripts register
	// into it either way.
	Hooks *hooks.Registry

	// Blocks is the optional Lua block registry. Nil creates a fresh
	// registry; scripts loaded from Scripts register into it either way.
	Blocks *lua.Blocks

	// Scripts is the Lua script source loaded into the profile. Nil
	// defaults to the content Source, matching site/lua's same-Source
	// convention, with no hard-coded directory name.
	Scripts fs.FS

	// Extensions are extra goldmark extensions applied after the docs
	// extensions and the profile's Lua block extension.
	Extensions []goldmark.Extender
}

// Profile is the resolved unified docs profile shared by static export, live
// preview, and the docs command. It carries the content source, resolved
// site.toml config, theme, asset set and prefix, Markdown options, hook
// registry, and Lua block registry/scripts.
type Profile struct {
	// Dir is the content directory the profile was resolved from, when any.
	Dir string

	// Source is the content filesystem pages are loaded from.
	Source fs.FS

	// SiteFile is the parsed content site.toml, or nil when absent.
	SiteFile *SiteFile

	// Title is the resolved site title.
	Title string

	// Info is the resolved site branding/meta.
	Info site.SiteInfo

	// Sections are the resolved content namespaces.
	Sections []site.Section

	// Redirects are the content site.toml and programmatic redirects.
	Redirects []site.Redirect

	// API is the resolved optional API docs configuration (the content
	// site.toml [api] spec source). Its zero value disables the API page.
	API site.API

	// Mark is the resolved Markdown pipeline (view defaults plus site.toml
	// overrides).
	Mark view.Markdown

	// Layout is the resolved theme and assets directories.
	Layout Layout

	// Theme is the loaded docs theme.
	Theme theme.Theme

	// Assets is the resolved asset set (project frontend over theme assets,
	// or nil when neither exists).
	Assets *asset.Assets

	// AssetPrefix is the effective asset URL prefix.
	AssetPrefix string

	// IndexBudget is the search-index byte budget (0 uses the renderer
	// default).
	IndexBudget int

	// Hooks is the hook registry for this profile, including scripts loaded
	// from Scripts.
	Hooks *hooks.Registry

	// Blocks is the Lua block registry for this profile, including scripts
	// loaded from Scripts.
	Blocks *lua.Blocks

	// Extensions are the goldmark extenders attached to the docs profile:
	// the Lua block extension when blocks are active, followed by extras.
	Extensions []goldmark.Extender

	// Scripts is the Lua script source loaded by this profile.
	Scripts fs.FS

	env       *hexlua.Environment
	closeOnce sync.Once
	closeErr  error
}

// ResolveProfile resolves the unified docs profile from opts. It is the one
// construction path shared by static export, live preview, and the CLI, so
// Markdown options, frontmatter rules, theme, assets, site config, hooks, and
// Lua blocks agree across served and exported output.
func ResolveProfile(opts ProfileOptions) (*Profile, error) {
	source, dir, err := resolveProfileSource(opts)
	if err != nil {
		return nil, err
	}

	sf, err := resolveProfileSiteFile(opts, dir)
	if err != nil {
		return nil, err
	}

	explicitPrefix := ResolveAssetPrefix(sf, opts.AssetPrefix)
	if err := ValidateAssetPrefix(explicitPrefix); err != nil {
		return nil, err
	}

	apiSpec := ""
	if sf != nil {
		apiSpec = sf.API.Spec
	}

	api, err := ResolveAPISpec(source, dir, apiSpec)
	if err != nil {
		return nil, err
	}

	info := resolveProfileInfo(opts, sf, dir)

	sections, err := ResolveSections(sf, source)
	if err != nil {
		return nil, fmt.Errorf("scan content: %w", err)
	}

	layoutDir := dir
	if layoutDir == "" && opts.Source != nil {
		layoutDir = "."
	}

	layout := ResolveLayout(layoutDir, sf, opts.ThemeDir, opts.AssetsDir)

	brand, err := LoadTheme(layout.Theme)
	if err != nil {
		return nil, err
	}

	assets, assetPrefix, err := ResolveAssets(brand, nil, layout.Assets, explicitPrefix)
	if err != nil {
		return nil, err
	}

	runtime, err := bootProfileRuntime(opts, source)
	if err != nil {
		return nil, err
	}

	redirects := append(append([]site.Redirect{}, ResolveRedirects(sf)...), opts.Redirects...)

	indexBudget := 0
	if sf != nil {
		indexBudget = sf.Search.IndexBudget
	}

	return &Profile{
		Dir:         dir,
		Source:      source,
		SiteFile:    sf,
		Title:       info.Title,
		Info:        info,
		Sections:    sections,
		Redirects:   redirects,
		API:         api,
		Mark:        MarkdownPipeline(sf),
		Layout:      layout,
		Theme:       brand,
		Assets:      assets,
		AssetPrefix: assetPrefix,
		IndexBudget: indexBudget,
		Hooks:       runtime.registry,
		Blocks:      runtime.blocks,
		Extensions:  runtime.extensions,
		Scripts:     runtime.scripts,
		env:         runtime.env,
	}, nil
}

// profileRuntime is the hook/block/script half of a resolved profile.
type profileRuntime struct {
	registry   *hooks.Registry
	blocks     *lua.Blocks
	scripts    fs.FS
	env        *hexlua.Environment
	extensions []goldmark.Extender
}

// resolveProfileSiteFile reads the content tree's optional site.toml from the
// supplied source FS or the content directory.
func resolveProfileSiteFile(opts ProfileOptions, dir string) (*SiteFile, error) {
	if opts.Source != nil {
		return LoadSiteFileFS(opts.Source)
	}

	return LoadSiteFile(dir)
}

// resolveProfileInfo resolves the site title and branding from flags,
// site.toml, and the content directory name.
func resolveProfileInfo(opts ProfileOptions, sf *SiteFile, dir string) site.SiteInfo {
	title := opts.Title
	if title == "" && sf != nil {
		title = sf.Title
	}

	if title == "" {
		if dir != "" {
			title = Humanize(baseName(dir))
		} else {
			title = "Docs"
		}
	}

	info := site.SiteInfo{Title: title}
	if sf != nil {
		info.Description = sf.Description
		info.GitHubURL = sf.GitHubURL
	}

	return info
}

// bootProfileRuntime creates the profile's fresh hook registry, Lua block
// registry and environment, loads scripts from the profile script FS, and
// assembles the goldmark extension list.
func bootProfileRuntime(opts ProfileOptions, source fs.FS) (*profileRuntime, error) {
	registry := opts.Hooks
	if registry == nil {
		registry = hooks.New()
	}

	blocks := opts.Blocks
	if blocks == nil {
		blocks = lua.NewBlocks()
	}

	scripts := opts.Scripts
	if scripts == nil {
		scripts = source
	}

	env := hexlua.New()

	if err := lua.New(lua.Bindings{Blocks: blocks, Hooks: registry}).Install(env); err != nil {
		_ = env.Close()

		return nil, fmt.Errorf("site profile: install site Lua module: %w", err)
	}

	if err := lua.LoadFS(env, scripts); err != nil {
		_ = env.Close()

		return nil, err
	}

	extensions := make([]goldmark.Extender, 0, len(opts.Extensions)+1)
	if opts.Blocks != nil || len(blocks.Names()) > 0 {
		extensions = append(extensions, blocks.Extension())
	}

	extensions = append(extensions, opts.Extensions...)

	return &profileRuntime{
		registry:   registry,
		blocks:     blocks,
		scripts:    scripts,
		env:        env,
		extensions: extensions,
	}, nil
}

// resolveProfileSource picks the content FS and directory root. A custom
// Source wins over Dir for page reads; Dir stays the layout anchor when set.
func resolveProfileSource(opts ProfileOptions) (fs.FS, string, error) {
	if opts.Source != nil {
		return opts.Source, opts.Dir, nil
	}

	if opts.Dir == "" {
		return nil, "", errors.New("content directory is required")
	}

	info, err := os.Stat(opts.Dir)
	if err != nil {
		return nil, "", fmt.Errorf("content directory %q: %w", opts.Dir, err)
	}

	if !info.IsDir() {
		return nil, "", fmt.Errorf("content directory %q: not a directory", opts.Dir)
	}

	return os.DirFS(opts.Dir), opts.Dir, nil
}

// baseName returns the final path segment used for the fallback site title.
func baseName(dir string) string {
	return filepath.Base(filepath.Clean(dir))
}

// Close releases the profile's Lua environment. It is safe to call more than
// once; the profile owns the environment created for its scripts.
func (p *Profile) Close() error {
	if p == nil {
		return nil
	}

	p.closeOnce.Do(func() {
		if p.env != nil {
			p.closeErr = p.env.Close()
		}
	})

	return p.closeErr
}

// SiteOptions returns the site.Build options this profile resolves to:
// content source, sections, info, Markdown config, redirects, asset prefix,
// hook registry, and Markdown extensions.
func (p *Profile) SiteOptions() site.Options {
	return site.Options{
		Source:      p.Source,
		Sections:    append([]site.Section(nil), p.Sections...),
		Info:        p.Info,
		AssetPrefix: p.AssetPrefix,
		Mark:        p.Mark,
		Extensions:  append([]goldmark.Extender(nil), p.Extensions...),
		Hooks:       p.Hooks,
		Redirects:   append([]site.Redirect(nil), p.Redirects...),
		API:         p.API,
	}
}

// RenderOptions returns the render.New options this profile resolves to:
// theme, resolved asset URL function and prefix, search budget, and whether
// emitted URLs are static directory-style URLs.
func (p *Profile) RenderOptions(staticURLs bool) render.Options {
	return render.Options{
		Theme:       p.Theme,
		Asset:       asset.URLFunc(p.Assets, p.AssetPrefix),
		AssetPrefix: p.AssetPrefix,
		StaticURLs:  staticURLs,
		IndexBudget: p.IndexBudget,
	}
}
