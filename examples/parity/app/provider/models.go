package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/model"
	modelauthz "github.com/jordanbrauer/hex/model/authz"
	modelprovider "github.com/jordanbrauer/hex/model/provider"
	"github.com/jordanbrauer/hex/provider"

	"github.com/jordanbrauer/hex/examples/parity/domain/work"
)

// DispatcherBinding is the container key for the shared model dispatcher.
const DispatcherBinding = "model_dispatcher"

// ModelsProvider exposes model definitions once the database and authorizer
// are booted.
type ModelsProvider struct {
	provider.Base
}

// Boot resolves repositories and the authorizer, then contributes the Project
// and Task definitions to the app catalog with hooks and policies attached.
func (ModelsProvider) Boot(_ context.Context, app provider.Application) error {
	catalog, err := container.Make[*model.Catalog](app, "models")
	if err != nil {
		return fmt.Errorf("parity: resolve catalog: %w", err)
	}

	projectRepo, err := container.Make[work.ProjectRepository](app, ProjectRepositoryBinding)
	if err != nil {
		return err
	}

	taskRepo, err := container.Make[work.TaskRepository](app, TaskRepositoryBinding)
	if err != nil {
		return err
	}

	authorizer, err := container.Make[*auth.Authorizer](app, AuthorizerBinding)
	if err != nil {
		return err
	}

	projectPolicy, err := modelauthz.NewPolicy[work.Project](authorizer)
	if err != nil {
		return err
	}

	taskPolicy, err := modelauthz.NewPolicy[work.Task](authorizer)
	if err != nil {
		return err
	}

	emit := func(event string, data ...any) error { return app.Emit(event, data...) }

	return catalog.Register(
		model.Define[work.Project](
			model.WithRepository(projectRepo),
			model.WithHooks(work.ProjectHooks(time.Now, emit)),
			model.WithPolicy(projectPolicy),
		),
		model.Define[work.Task](
			model.WithRepository(taskRepo),
			model.WithHooks(work.TaskHooks(time.Now, emit)),
			model.WithPolicy(taskPolicy),
		),
	)
}

// Catalog wires the empty app-level catalog; ModelsProvider contributes the
// definitions during Boot.
func Catalog() *modelprovider.Provider { return &modelprovider.Provider{} }

// Dispatcher lazily builds the shared model dispatcher from the catalog.
type Dispatcher struct {
	provider.Base
}

// Register binds the dispatcher singleton.
func (Dispatcher) Register(app provider.Application) error {
	app.Singleton(DispatcherBinding, func(c *container.Container) (any, error) {
		catalog, err := container.Make[*model.Catalog](c, "models")
		if err != nil {
			return nil, err
		}

		return model.NewDispatcher(catalog)
	})

	return nil
}
