package command

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"

	"github.com/jordanbrauer/hex/examples/widgets/app/provider"
	"github.com/jordanbrauer/hex/examples/widgets/database/seeders"
	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
)

// Seed returns the `seed` command. The app bootstraps and migrates before
// commands run; Seed resolves the repository binding from the booted
// container and runs DatabaseSeeder. It never seeds automatically on boot.
func Seed(app *hex.App) *cobra.Command {
	return &cobra.Command{
		Use:   "seed",
		Short: "Run database seeders",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repo, err := container.Make[widget.Repository](app, provider.WidgetRepositoryBinding)
			if err != nil {
				return fmt.Errorf("resolve widget repository: %w", err)
			}

			if err := (seeders.DatabaseSeeder{}).Run(cmd.Context(), seeders.Deps{Widgets: repo}); err != nil {
				return err
			}

			return nil
		},
	}
}
