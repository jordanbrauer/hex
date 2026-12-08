// Package provider is the default hex/i18n service provider.
//
// It constructs a Translator from a caller-supplied gettext tree and
// installs it as hex/i18n's package-level default so consumers can
// call i18n.T(...) without threading a *Translator around. When a
// shared hex/lua environment is bound, it also installs the "i18n"
// Lua module; without one, that step is a silent no-op.
package provider

import (
	"errors"
	"io/fs"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/i18n"
	i18nlua "github.com/jordanbrauer/hex/i18n/lua"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/provider"
)

// Provider wires an *i18n.Translator into the container and installs
// it as the package-level default.
type Provider struct {
	provider.Base

	// Binding is the container name for the translator. Defaults to
	// "translator".
	Binding string

	// FS is the fs.FS containing the gettext tree.
	FS fs.FS

	// Root is the subdirectory within FS. Empty means the FS root.
	Root string

	// Languages must be non-empty (e.g. []string{"en", "es"}).
	Languages []string

	// Domains lists domains to load. Empty means []string{"messages"}.
	Domains []string

	// Fallback is the language selected initially, before any Use call.
	// Empty means the first entry in Languages. It is not a per-key
	// fallback for a missing translation.
	Fallback string

	// SkipDefault, when true, prevents installing this translator via
	// i18n.SetDefault. Default behavior is to install so package-level
	// i18n.T() works without threading a *Translator around. Set to
	// true if you manage multiple translators manually.
	SkipDefault bool

	tr *i18n.Translator
}

// Register loads locales and binds the translator.
func (p *Provider) Register(app provider.Application) error {
	if len(p.Languages) == 0 {
		return errors.New("i18n/provider: Languages is required")
	}

	binding := p.Binding
	if binding == "" {
		binding = "translator"
	}

	tr, err := i18n.NewTranslator(i18n.Options{
		FS:        p.FS,
		Root:      p.Root,
		Languages: p.Languages,
		Domains:   p.Domains,
		Fallback:  p.Fallback,
	})
	if err != nil {
		return err
	}

	p.tr = tr

	if !p.SkipDefault {
		i18n.SetDefault(tr)
	}

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.tr, nil
	})

	return p.installLuaModule(app)
}

// installLuaModule installs the 'i18n' Lua module against the shared
// *hex/lua.Environment when one is bound. Silent no-op otherwise — hex/i18n
// is usable without Lua.
//
// Like the other binding providers, the environment must already be bound
// when Register runs, i.e. hex/lua/provider is registered before this one.
func (p *Provider) installLuaModule(app provider.Application) error {
	env, err := container.Make[*hexlua.Environment](app, "lua")
	if err != nil || env == nil {
		return nil
	}

	return i18nlua.New(i18nlua.Bindings{Translator: p.tr}).Install(env)
}
