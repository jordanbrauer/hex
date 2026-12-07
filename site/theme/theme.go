// Package theme defines the presentation boundary for hex/site: templates,
// assets, and design tokens. A theme is an fs.FS (embed-friendly) and
// overlayable, so a brand theme can override a subset and inherit the rest
// from the default.
package theme

import (
	"errors"
	"html/template"
	"io/fs"
	"sort"
	"strings"
)

// Tokens are typed design tokens rendered to CSS custom properties.
type Tokens struct {
	ColorBackground string
	ColorSurface    string
	ColorText       string
	ColorMuted      string
	ColorAccent     string
	ColorAccentText string
	ColorBorder     string
	FontSans        string
	FontMono        string
	Radius          string
	Gap             string
	MaxWidth        string
	Custom          map[string]string
}

// CSS renders the tokens as a :root{ --hex-*: … } block.
func (t Tokens) CSS() template.CSS {
	var b strings.Builder

	b.WriteString(":root{")

	set := func(name, v string) {
		if v == "" {
			return
		}

		b.WriteString("--hex-")
		b.WriteString(name)
		b.WriteByte(':')
		b.WriteString(v)
		b.WriteByte(';')
	}

	set("color-bg", t.ColorBackground)
	set("color-surface", t.ColorSurface)
	set("color-text", t.ColorText)
	set("color-muted", t.ColorMuted)
	set("color-accent", t.ColorAccent)
	set("color-accent-text", t.ColorAccentText)
	set("color-border", t.ColorBorder)
	set("font-sans", t.FontSans)
	set("font-mono", t.FontMono)
	set("radius", t.Radius)
	set("gap", t.Gap)
	set("max-width", t.MaxWidth)

	for _, k := range sortedKeys(t.Custom) {
		set("custom-"+k, t.Custom[k])
	}

	b.WriteString("}")

	return template.CSS(b.String()) //nolint:gosec // G203: CSS built from the site author's trusted theme values
}

// Theme supplies everything a site needs to render.
type Theme interface {
	// Name identifies the theme.
	Name() string

	// Templates is the template root: pages plus a shared partials dir.
	Templates() fs.FS

	// Assets is the static asset root served under the asset URL prefix.
	Assets() fs.FS

	// Tokens are the design tokens rendered inline as CSS variables.
	Tokens() Tokens

	// Funcs are additional template functions.
	Funcs() template.FuncMap
}

// Option configures a FromFS theme.
type Option func(*static)

// WithName sets the theme name.
func WithName(n string) Option { return func(s *static) { s.name = n } }

// WithTokens sets the theme's design tokens.
func WithTokens(t Tokens) Option { return func(s *static) { s.tokens = t } }

// WithFuncs sets additional template functions.
func WithFuncs(f template.FuncMap) Option { return func(s *static) { s.funcs = f } }

// static is a single-FS theme.
type static struct {
	name      string
	templates fs.FS
	assets    fs.FS
	tokens    Tokens
	funcs     template.FuncMap
}

func (s static) Name() string            { return s.name }
func (s static) Templates() fs.FS        { return s.templates }
func (s static) Assets() fs.FS           { return s.assets }
func (s static) Tokens() Tokens          { return s.tokens }
func (s static) Funcs() template.FuncMap { return s.funcs }

// FromFS builds a theme from template and asset filesystems.
func FromFS(templates, assets fs.FS, opts ...Option) Theme {
	s := static{name: "theme", templates: templates, assets: assets}

	for _, o := range opts {
		o(&s)
	}

	return s
}

// Overlay composites themes; later layers override earlier ones file-by-file,
// and token/func keys merge with later layers winning.
func Overlay(base Theme, layers ...Theme) Theme {
	all := make([]Theme, 0, len(layers)+1)

	for i := len(layers) - 1; i >= 0; i-- {
		all = append(all, layers[i]) // highest priority first
	}

	all = append(all, base)

	return &merged{layers: all}
}

// merged is a theme built from several layers in priority order (0 highest).
type merged struct{ layers []Theme }

func (m *merged) Name() string { return m.layers[0].Name() }

func (m *merged) Templates() fs.FS {
	return overlay{fsys: m.fsOf(func(t Theme) fs.FS { return t.Templates() })}
}

func (m *merged) Assets() fs.FS {
	return overlay{fsys: m.fsOf(func(t Theme) fs.FS { return t.Assets() })}
}

// fsOf collects non-nil filesystems from layers in priority order.
func (m *merged) fsOf(get func(Theme) fs.FS) []fs.FS {
	out := make([]fs.FS, 0, len(m.layers))

	for _, t := range m.layers {
		if f := get(t); f != nil {
			out = append(out, f)
		}
	}

	return out
}

func (m *merged) Tokens() Tokens {
	var out Tokens

	for i := len(m.layers) - 1; i >= 0; i-- { // lowest priority first
		out = mergeTokens(out, m.layers[i].Tokens())
	}

	return out
}

func (m *merged) Funcs() template.FuncMap {
	out := template.FuncMap{}

	for i := len(m.layers) - 1; i >= 0; i-- {
		for k, v := range m.layers[i].Funcs() {
			out[k] = v
		}
	}

	return out
}

func mergeTokens(base, over Tokens) Tokens {
	pick := func(a, b string) string {
		if b != "" {
			return b
		}

		return a
	}

	out := Tokens{
		ColorBackground: pick(base.ColorBackground, over.ColorBackground),
		ColorSurface:    pick(base.ColorSurface, over.ColorSurface),
		ColorText:       pick(base.ColorText, over.ColorText),
		ColorMuted:      pick(base.ColorMuted, over.ColorMuted),
		ColorAccent:     pick(base.ColorAccent, over.ColorAccent),
		ColorAccentText: pick(base.ColorAccentText, over.ColorAccentText),
		ColorBorder:     pick(base.ColorBorder, over.ColorBorder),
		FontSans:        pick(base.FontSans, over.FontSans),
		FontMono:        pick(base.FontMono, over.FontMono),
		Radius:          pick(base.Radius, over.Radius),
		Gap:             pick(base.Gap, over.Gap),
		MaxWidth:        pick(base.MaxWidth, over.MaxWidth),
	}

	if len(base.Custom) > 0 || len(over.Custom) > 0 {
		out.Custom = make(map[string]string, len(base.Custom)+len(over.Custom))

		for k, v := range base.Custom {
			out.Custom[k] = v
		}

		for k, v := range over.Custom {
			out.Custom[k] = v
		}
	}

	return out
}

// overlay resolves files from several filesystems in priority order.
type overlay struct{ fsys []fs.FS }

func (o overlay) Open(name string) (fs.File, error) {
	for _, l := range o.fsys {
		f, err := l.Open(name)
		if err == nil {
			return f, nil
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}

	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (o overlay) ReadDir(name string) ([]fs.DirEntry, error) {
	seen := make(map[string]fs.DirEntry)

	found := false

	for _, l := range o.fsys {
		entries, err := fs.ReadDir(l, name)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}

			return nil, err
		}

		found = true

		for _, e := range entries {
			if _, ok := seen[e.Name()]; !ok {
				seen[e.Name()] = e
			}
		}
	}

	if !found {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}

	out := make([]fs.DirEntry, 0, len(seen))
	for _, e := range seen {
		out = append(out, e)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })

	return out, nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	return keys
}
