package provider

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jordanbrauer/hex/auth"
	authprovider "github.com/jordanbrauer/hex/auth/provider"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"

	"github.com/jordanbrauer/hex/examples/parity/domain/user"
	"github.com/jordanbrauer/hex/examples/parity/domain/work"
	"github.com/jordanbrauer/hex/examples/parity/infrastructure/sqlite"
)

// Container keys for the app's repositories and policy registry.
const (
	UserRepositoryBinding    = "user_repository"
	ProjectRepositoryBinding = "project_repository"
	TaskRepositoryBinding    = "task_repository"
	AuthorizerBinding        = "authz"
)

// DataProvider lazily binds the SQLite repositories. Factories resolve the
// database when first needed, so Register performs no I/O.
type DataProvider struct {
	provider.Base
}

// Register binds each repository singleton.
func (DataProvider) Register(app provider.Application) error {
	app.Singleton(UserRepositoryBinding, func(c *container.Container) (any, error) {
		db, err := container.Make[*sql.DB](c, "db")
		if err != nil {
			return nil, err
		}

		return sqlite.NewUserRepository(db), nil
	})

	app.Singleton(ProjectRepositoryBinding, func(c *container.Container) (any, error) {
		db, err := container.Make[*sql.DB](c, "db")
		if err != nil {
			return nil, err
		}

		return sqlite.NewProjectRepository(db)
	})

	app.Singleton(TaskRepositoryBinding, func(c *container.Container) (any, error) {
		db, err := container.Make[*sql.DB](c, "db")
		if err != nil {
			return nil, err
		}

		return sqlite.NewTaskRepository(db)
	})

	return nil
}

// Auth wires session auth over the SQLite user repository and binds the
// typed work authorizer under AuthorizerBinding.
type Auth struct {
	provider.Base

	inner *authprovider.Provider[user.User]
}

// AuthProvider builds the auth provider.
func AuthProvider() *Auth {
	a := &Auth{inner: &authprovider.Provider[user.User]{}}

	a.inner.FileMapper = func(_ context.Context, username string) (*user.User, auth.Principal, error) {
		return &user.User{ID: username, Email: username}, auth.NewUserPrincipal(username, nil, nil), nil
	}

	return a
}

// Register binds the authorizer and wires the user repository factory before
// delegating to the auth provider.
func (a *Auth) Register(app provider.Application) error {
	authorizer, err := work.Authorizer()
	if err != nil {
		return fmt.Errorf("parity: build authorizer: %w", err)
	}

	app.Singleton(AuthorizerBinding, func(*container.Container) (any, error) {
		return authorizer, nil
	})

	a.inner.Factory = func(ctx context.Context, _ authprovider.Config) (auth.UserProvider[user.User], auth.PasswordProvider[user.User], error) {
		repo, err := container.Make[*sqlite.UserRepository](app, UserRepositoryBinding)
		if err != nil {
			return nil, nil, err
		}

		return repo, repo, nil
	}

	return a.inner.Register(app)
}

// Boot delegates to the auth provider.
func (a *Auth) Boot(ctx context.Context, app provider.Application) error {
	return a.inner.Boot(ctx, app)
}

// Shutdown releases auth services.
func (a *Auth) Shutdown(ctx context.Context, app provider.Application) error {
	return a.inner.Shutdown(ctx, app)
}
