package theme

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/pelletier/go-toml/v2"
)

// themeFile mirrors a theme directory's theme.toml.
type themeFile struct {
	Theme struct {
		Name string `toml:"name"`
	} `toml:"theme"`
	Tokens map[string]string `toml:"tokens"`
}

// FromDirectory loads a theme from an on-disk (or embedded) directory:
//
//	theme/
//	├── theme.toml     # optional: [theme] name, [tokens] …
//	├── templates/     # required: pages and partials
//	└── assets/        # optional: CSS/JS/images
//
// Token keys are the kebab-case names Tokens.CSS emits (color-bg,
// color-accent, font-sans, radius, …); unrecognised keys land in
// Tokens.Custom under "custom-<key>". Overlay the result on Default() to
// inherit everything the brand theme does not override:
//
//	brand, err := theme.FromDirectory(os.DirFS("theme"))
//	th := theme.Overlay(theme.Default(), brand)
func FromDirectory(fsys fs.FS) (Theme, error) {
	templates, err := fs.Sub(fsys, "templates")
	if err != nil {
		return nil, fmt.Errorf("theme: %w (a theme directory needs a templates/ dir)", err)
	}

	if _, err := fs.Stat(templates, "."); err != nil {
		return nil, fmt.Errorf("theme: templates dir: %w", err)
	}

	var assets fs.FS

	assetsSub, err := fs.Sub(fsys, "assets")
	if err == nil {
		if _, statErr := fs.Stat(assetsSub, "."); statErr == nil {
			assets = assetsSub
		}
	}

	opts := []Option{WithName("custom")}

	if tf, err := loadThemeFile(fsys); err != nil {
		return nil, err
	} else if tf != nil {
		if tf.Theme.Name != "" {
			opts = append(opts, WithName(tf.Theme.Name))
		}

		if len(tf.Tokens) > 0 {
			opts = append(opts, WithTokens(tokensFromMap(tf.Tokens)))
		}
	}

	return FromFS(templates, assets, opts...), nil
}

// loadThemeFile decodes an optional theme.toml.
func loadThemeFile(fsys fs.FS) (*themeFile, error) {
	data, err := fs.ReadFile(fsys, "theme.toml")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil // theme.toml is optional
		}

		return nil, fmt.Errorf("theme: read theme.toml: %w", err)
	}

	var tf themeFile
	if err := toml.Unmarshal(data, &tf); err != nil {
		return nil, fmt.Errorf("theme: parse theme.toml: %w", err)
	}

	return &tf, nil
}

// tokensFromMap maps theme.toml [tokens] keys onto Tokens fields: the
// kebab-case names Tokens.CSS emits. Unknown keys become custom tokens.
func tokensFromMap(m map[string]string) Tokens {
	var t Tokens

	for key, value := range m {
		switch key {
		case "color-bg", "color-background":
			t.ColorBackground = value
		case "color-surface":
			t.ColorSurface = value
		case "color-text":
			t.ColorText = value
		case "color-muted":
			t.ColorMuted = value
		case "color-accent":
			t.ColorAccent = value
		case "color-accent-text":
			t.ColorAccentText = value
		case "color-border":
			t.ColorBorder = value
		case "font-sans":
			t.FontSans = value
		case "font-mono":
			t.FontMono = value
		case "radius":
			t.Radius = value
		case "gap":
			t.Gap = value
		case "max-width":
			t.MaxWidth = value
		default:
			if t.Custom == nil {
				t.Custom = map[string]string{}
			}

			t.Custom[key] = value
		}
	}

	return t
}
