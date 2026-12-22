package command

import (
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"

	"github.com/jordanbrauer/hex/examples/parity/app/provider"
	"github.com/jordanbrauer/hex/examples/parity/database/seeders"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
	"github.com/jordanbrauer/hex/examples/parity/infrastructure/sqlite"
)

// Seed runs every app seeder. Seeding never happens automatically on boot.
func Seed(app *hex.App) *cobra.Command {
	return &cobra.Command{
		Use:   "seed",
		Short: "seed the database with fixture data",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			users, err := container.Make[*sqlite.UserRepository](app, provider.UserRepositoryBinding)
			if err != nil {
				return err
			}

			projects, err := container.Make[work.ProjectRepository](app, provider.ProjectRepositoryBinding)
			if err != nil {
				return err
			}

			tasks, err := container.Make[work.TaskRepository](app, provider.TaskRepositoryBinding)
			if err != nil {
				return err
			}

			return (seeders.DatabaseSeeder{}).Run(cmd.Context(), seeders.Deps{
				Users:    users,
				Projects: projects,
				Tasks:    tasks,
			})
		},
	}
}
