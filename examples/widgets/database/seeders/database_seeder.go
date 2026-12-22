// Package seeders holds the application's database seeders. Seeders are
// ordinary app-owned code that write through domain repositories and factories
// rather than raw SQL.
package seeders

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

// Deps are the repositories seeders write through. The seed command resolves
// them from the booted application container after migrations have run.
type Deps struct {
	Widgets widget.Repository
}

// DatabaseSeeder composes every application seeder explicitly, mirroring
// Laravel's DatabaseSeeder.
type DatabaseSeeder struct{}

// Run invokes each child seeder in order.
func (DatabaseSeeder) Run(ctx context.Context, deps Deps) error {
	if err := (WidgetSeeder{}).Run(ctx, deps); err != nil {
		return fmt.Errorf("database seeder: %w", err)
	}

	return nil
}
