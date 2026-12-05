// Package provider is the default hex/content service provider.
//
// It reads markdown pipeline settings from the "content" config
// namespace, builds a *content.Loader over the consumer-supplied content
// FS, and binds it into the container under "content". The content tree
// itself is app-specific — only the app knows whether its content ships
// in an embed.FS or is read from disk — so Source is a provider field,
// not config.
package provider

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jordanbrauer/hex/config"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/content"
	"github.com/jordanbrauer/hex/provider"
)

//go:embed config
var configFS embed.FS

// Configs returns the embedded default TOML + CUE files this provider
// contributes to hex/config. Add it to hex/config.Provider.Sources.
func Configs() fs.FS {
	sub, err := fs.Sub(configFS, "config")
	if err != nil {
		panic("content/provider: embedded config subdir missing: " + err.Error())
	}

	return sub
}

// Provider binds a configured *content.Loader into the container.
type Provider struct {
	provider.Base

	// Source is the filesystem the app's content tree lives in
	// (embed.FS, os.DirFS, …). Required.
	Source fs.FS

	// Include filters which paths load; nil loads every .md file.
	Include func(path string) bool

	// Slug overrides slug derivation; nil uses content's default.
	Slug func(path string) string

	// Namespace is the config namespace read for markdown settings.
	// Defaults to "content".
	Namespace string

	loader *content.Loader
}

// markdownConfig mirrors the content config namespace.
type markdownConfig struct {
	GFM            bool `mapstructure:"gfm"`
	Footnotes      bool `mapstructure:"footnotes"`
	DefinitionList bool `mapstructure:"definition_list"`
	Typographer    bool `mapstructure:"typographer"`
	Linkify        bool `mapstructure:"linkify"`
	Highlight      bool `mapstructure:"highlight"`
	Unsafe         bool `mapstructure:"unsafe"`
}

// Register reads the markdown pipeline config, builds the Loader, and
// binds it as "content".
func (p *Provider) Register(app provider.Application) error {
	if p.Source == nil {
		return errors.New("content/provider: Source is required (supply your content FS)")
	}

	store, err := container.Make[*config.Store](app, "config")
	if err != nil {
		return fmt.Errorf("content/provider: resolve config: %w", err)
	}

	ns := p.Namespace
	if ns == "" {
		ns = "content"
	}

	var mc markdownConfig
	if err := store.Unmarshal(ns, &mc); err != nil {
		return fmt.Errorf("content/provider: decode namespace %q: %w", ns, err)
	}

	p.loader = &content.Loader{
		Source:  p.Source,
		Include: p.Include,
		Slug:    p.Slug,
		Mark: content.Markdown{
			GFM:            mc.GFM,
			Footnotes:      mc.Footnotes,
			DefinitionList: mc.DefinitionList,
			Typographer:    mc.Typographer,
			Linkify:        mc.Linkify,
			Highlight:      mc.Highlight,
			Unsafe:         mc.Unsafe,
		},
	}

	app.Singleton("content", func(*container.Container) (any, error) {
		return p.loader, nil
	})

	return nil
}
