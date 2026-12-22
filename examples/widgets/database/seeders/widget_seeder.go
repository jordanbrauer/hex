package seeders

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/examples/widgets/database/factories"
)

// WidgetSeeder seeds demo widgets through the widget factory.
type WidgetSeeder struct{}

// Run creates two draft widgets and one published widget through the widget
// factory using its deterministic seeded defaults.
func (WidgetSeeder) Run(ctx context.Context, deps Deps) error {
	if deps.Widgets == nil {
		return fmt.Errorf("widget seeder: widget repository is nil")
	}

	factory := factories.NewWidgetFactory(deps.Widgets)

	if _, err := factory.Count(2).Draft().Create(ctx); err != nil {
		return fmt.Errorf("widget seeder: %w", err)
	}

	if _, err := factory.Count(1).Published().Create(ctx); err != nil {
		return fmt.Errorf("widget seeder: published widget: %w", err)
	}

	return nil
}
