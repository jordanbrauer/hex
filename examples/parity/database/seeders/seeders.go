// Package seeders holds app-owned database seeders composed by the seed
// command. Seeding never runs automatically on boot.
package seeders

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/hash"

	"github.com/jordanbrauer/hex/examples/parity/database/factories"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
	"github.com/jordanbrauer/hex/examples/parity/infrastructure/sqlite"
)

// Deps are the repositories a seeder writes through.
type Deps struct {
	Users    *sqlite.UserRepository
	Projects work.ProjectRepository
	Tasks    work.TaskRepository
}

// DatabaseSeeder composes the fixture's seeders.
type DatabaseSeeder struct{}

// UserSeeder creates the demo admin and editor accounts.
type UserSeeder struct{}

// WorkSeeder creates projects and tasks through factories.
type WorkSeeder struct{}

// Run runs every seeder against deps.
func (DatabaseSeeder) Run(ctx context.Context, deps Deps) error {
	if err := (UserSeeder{}).Run(ctx, deps); err != nil {
		return err
	}

	return (WorkSeeder{}).Run(ctx, deps)
}

// UserSeeder ensures the demo admin and editor accounts exist.
func (UserSeeder) Run(ctx context.Context, deps Deps) error {
	if deps.Users == nil {
		return fmt.Errorf("user seeder: user repository is nil")
	}

	accounts := []struct{ email, role, password string }{
		{"admin@parity.test", "admin", "parity-secret"},
		{"editor@parity.test", "editor", "editor-secret"},
	}

	for _, account := range accounts {
		if _, err := deps.Users.FindByEmail(ctx, account.email); err == nil {
			continue
		}

		encoded, err := hash.HashPassword(account.password)
		if err != nil {
			return fmt.Errorf("user seeder: hash password: %w", err)
		}

		if _, err := deps.Users.Create(ctx, account.email, account.role, encoded); err != nil {
			return fmt.Errorf("user seeder: create %s: %w", account.email, err)
		}
	}

	return nil
}

// WorkSeeder seeds two projects and tasks for each through factories.
func (WorkSeeder) Run(ctx context.Context, deps Deps) error {
	if deps.Projects == nil || deps.Tasks == nil {
		return fmt.Errorf("work seeder: project or task repository is nil")
	}

	projects, err := factories.NewProjectFactory(deps.Projects, factories.DefaultSeed).
		Count(2).
		State(func(p *work.Project) { p.Status = "active" }).
		Create(ctx)
	if err != nil {
		return fmt.Errorf("work seeder: projects: %w", err)
	}

	for i, project := range projects {
		if _, err := factories.NewTaskFactory(deps.Tasks, project.ID, factories.DefaultSeed+uint64(i+1)).
			Count(2).
			Create(ctx); err != nil {
			return fmt.Errorf("work seeder: tasks for %s: %w", project.ID, err)
		}
	}

	return nil
}
