package theme

import (
	"embed"
	"io/fs"
)

//go:embed templates
var templatesFS embed.FS

//go:embed assets
var assetsFS embed.FS

// Default returns the built-in hex/wiki theme: a clean, typography-first
// documentation theme with light/dark support and CSS custom properties for
// brand overrides. Consumers overlay their own theme on top
// (theme.Overlay(theme.Default(), brand)).
func Default() Theme {
	return FromFS(
		mustSub(templatesFS, "templates"),
		mustSub(assetsFS, "assets"),
		WithName("default"),
		WithTokens(DefaultTokens()),
	)
}

// DefaultTokens is the default theme's palette: neutral surfaces, a single
// accent, monospace code, generous spacing.
func DefaultTokens() Tokens {
	return Tokens{
		ColorBackground: "#ffffff",
		ColorSurface:    "#f6f7f9",
		ColorText:       "#1c1e21",
		ColorMuted:      "#6b7280",
		ColorAccent:     "#3056d3",
		ColorAccentText: "#ffffff",
		ColorBorder:     "#e3e6ea",
		FontSans:        `-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif`,
		FontMono:        `ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace`,
		Radius:          "8px",
		Gap:             "1rem",
		MaxWidth:        "46rem",
	}
}

// mustSub is a compile-time-safe fs.Sub for embedded subtrees.
func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic("wiki/theme: embedded subdir missing: " + err.Error())
	}

	return sub
}
