// Package provider wires the hex/model catalog into a hex application.
//
// The default app-level provider registers model.Define[T]() definitions and
// binds the resulting *model.Catalog into the container under "models". Plugin
// and domain providers contribute additional models through Contribute, which
// appends to the same catalog during Boot so registration order stays flexible.
package provider

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/model"
	"github.com/jordanbrauer/hex/provider"
)

// DefaultBinding is the container name used when a provider does not set
// Binding.
const DefaultBinding = "models"

// Provider builds and binds the app-level model catalog.
type Provider struct {
	provider.Base

	// Binding is the container name for the *model.Catalog. Defaults to
	// "models".
	Binding string

	// Models are the model definitions registered in the catalog.
	Models []model.Definition

	catalog *model.Catalog
}

// Register reflects and validates Models, then binds the catalog singleton.
// Bad model definitions fail Bootstrap here rather than at request time.
func (p *Provider) Register(app provider.Application) error {
	binding := p.Binding
	if binding == "" {
		binding = DefaultBinding
	}

	catalog, err := model.NewCatalog(p.Models...)
	if err != nil {
		return fmt.Errorf("model/provider: %w", err)
	}

	p.catalog = catalog

	app.Singleton(binding, func(*container.Container) (any, error) {
		return p.catalog, nil
	})

	return nil
}

// Catalog returns the catalog built by Register, or nil before Register runs.
func (p *Provider) Catalog() *model.Catalog { return p.catalog }

// Contribution appends model definitions to an existing app catalog during
// Boot. Use Contribute to build one for a plugin or domain provider.
type Contribution struct {
	provider.Base

	// Binding is the container name of the app's *model.Catalog. Defaults to
	// "models".
	Binding string

	// Models are the model definitions to append.
	Models []model.Definition
}

// Contribute returns a contribution provider that appends defs to the catalog
// bound under the default "models" name.
func Contribute(defs ...model.Definition) *Contribution {
	return &Contribution{Models: defs}
}

// ContributeTo returns a contribution provider that appends defs to the
// catalog bound under binding.
func ContributeTo(binding string, defs ...model.Definition) *Contribution {
	return &Contribution{Binding: binding, Models: defs}
}

// Boot resolves the app catalog and adds this provider's models. All
// providers have completed Register before any Boot runs, so a contribution
// works regardless of whether it was registered before or after the app-level
// catalog provider.
func (c *Contribution) Boot(_ context.Context, app provider.Application) error {
	binding := c.Binding
	if binding == "" {
		binding = DefaultBinding
	}

	catalog, err := container.Make[*model.Catalog](app, binding)
	if err != nil {
		return fmt.Errorf("model/provider: resolve catalog %q: %w", binding, err)
	}

	if err := catalog.Register(c.Models...); err != nil {
		return fmt.Errorf("model/provider: register contribution: %w", err)
	}

	return nil
}
