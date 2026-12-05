// Package sitecfg holds the config generation shared by `hex wiki serve` and
// `hex wiki build`: section discovery from a content tree, the generated
// wiki/server TOML namespaces, and display-name humanization.
package sitecfg

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/jordanbrauer/hex/asset"
	"github.com/jordanbrauer/hex/content"
	"github.com/jordanbrauer/hex/wiki"
	"github.com/jordanbrauer/hex/wiki/theme"
)

// DiscoverSections derives sections from a content tree's first-level
// directories. Files at the root belong to no section.
func DiscoverSections(source fs.FS) ([]wiki.Section, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}

	var sections []wiki.Section

	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue
		}

		sections = append(sections, wiki.Section{
			Name:   e.Name(),
			Prefix: "/" + e.Name() + "/",
			Title:  Humanize(e.Name()),
		})
	}

	return sections, nil
}

// SiteConfig renders the generated wiki config namespace.
func SiteConfig(title string, dev bool, sections []wiki.Section) string {
	var b strings.Builder

	b.WriteString("[site]\n")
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

// SiteFile is a content directory's optional wiki.toml: site identity and
// explicit sections. Flags and auto-discovery cover the zero-config case;
// this file is how a content tree carries its own structure.
type SiteFile struct {
	Site struct {
		Title       string `toml:"title"`
		Description string `toml:"description"`
		GitHubURL   string `toml:"github_url"`
	} `toml:"site"`

	Sections []struct {
		Name   string `toml:"name"`
		Prefix string `toml:"prefix"`
		Title  string `toml:"title"`
	} `toml:"sections"`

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

// LoadSiteFile reads <dir>/wiki.toml when present. A missing file is not an
// error: discovery defaults apply.
func LoadSiteFile(dir string) (*SiteFile, error) {
	data, err := os.ReadFile(filepath.Join(dir, "wiki.toml"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil //nolint:nilerr // optional file
		}

		return nil, fmt.Errorf("wiki: read %s: %w", filepath.Join(dir, "wiki.toml"), err)
	}

	var sf SiteFile
	if err := toml.Unmarshal(data, &sf); err != nil {
		return nil, fmt.Errorf("wiki: parse %s: %w", filepath.Join(dir, "wiki.toml"), err)
	}

	return &sf, nil
}

// ResolveSections returns the file's explicit sections when it has them,
// else the discovered ones.
func ResolveSections(sf *SiteFile, source fs.FS) ([]wiki.Section, error) {
	if sf != nil && len(sf.Sections) > 0 {
		out := make([]wiki.Section, 0, len(sf.Sections))
		for _, s := range sf.Sections {
			out = append(out, wiki.Section{Name: s.Name, Prefix: s.Prefix, Title: s.Title})
		}

		return out, nil
	}

	return DiscoverSections(source)
}

// LoadTheme resolves the site's theme directory. When dir is empty it looks
// for <contentDir>/theme; the engine ships no theme, so the project must
// supply one.
func LoadTheme(contentDir, dir string) (theme.Theme, error) {
	if dir == "" {
		dir = filepath.Join(contentDir, "theme")
	}

	th, err := theme.FromDirectory(os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("wiki: theme %q (pass --theme or add a theme/ dir next to your content): %w", dir, err)
	}

	return th, nil
}

// LoadAssets wraps the theme's static assets, plus an optional project
// frontend build directory, in a hex/asset set for serving. Returns nil when
// neither exists (no handler mounted).
func LoadAssets(th theme.Theme, dev bool, frontendDir string) (*asset.Assets, error) {
	var fsys []fs.FS

	if th != nil && th.Assets() != nil {
		fsys = append(fsys, th.Assets())
	}

	if frontendDir != "" {
		if _, err := os.Stat(frontendDir); err != nil {
			return nil, fmt.Errorf("wiki: frontend directory %q: %w", frontendDir, err)
		}

		fsys = append(fsys, os.DirFS(frontendDir))
	}

	if len(fsys) == 0 {
		return nil, nil
	}

	return asset.New(asset.Options{FS: union(fsys), Immutable: !dev})
}

// union resolves files from the first filesystem that has them; earlier
// entries win (a project build overrides a theme's bundled copy).
type unionFS []fs.FS

func union(fsys []fs.FS) fs.FS { return unionFS(fsys) }

func (u unionFS) Open(name string) (fs.File, error) {
	var firstErr error

	for _, f := range u {
		file, err := f.Open(name)
		if err == nil {
			return file, nil
		}

		if firstErr == nil {
			firstErr = err
		}
	}

	if firstErr == nil {
		firstErr = fs.ErrNotExist
	}

	return nil, firstErr
}

// MarkdownPipeline resolves the docs markdown pipeline for a content tree:
// the same defaults the provider applies (GFM, footnotes, typographer,
// linkify, class-based highlighting on; unsafe and definition lists off),
// overridden by [markdown] keys in wiki.toml.
func MarkdownPipeline(sf *SiteFile) content.Markdown {
	on := func(v *bool) bool { return v == nil || *v }

	var md content.Markdown

	if sf != nil {
		md.GFM = on(sf.Markdown.GFM)
		md.Footnotes = on(sf.Markdown.Footnotes)
		md.Typographer = on(sf.Markdown.Typographer)
		md.Linkify = on(sf.Markdown.Linkify)
		md.Highlight = on(sf.Markdown.Highlight)
		md.DefinitionList = sf.Markdown.DefinitionList
		md.Unsafe = sf.Markdown.Unsafe
	} else {
		md.GFM = true
		md.Footnotes = true
		md.Typographer = true
		md.Linkify = true
		md.Highlight = true
	}

	return md
}
