package provider

import (
	"context"
	"database/sql"
	"time"

	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/model"
	modelprovider "github.com/jordanbrauer/hex/model/provider"
	"github.com/jordanbrauer/hex/provider"

	"github.com/jordanbrauer/hex/examples/widgets/domain/widget"
	"github.com/jordanbrauer/hex/examples/widgets/infrastructure/sqlite"
)

// WidgetRepositoryBinding is the container key holding the app's
// widget.Repository. Seeders and commands resolve it rather than constructing
// their own adapter.
const WidgetRepositoryBinding = "widget_repository"

// ModelsProvider registers the application's model catalog and constructs the
// modelsql-backed SQLite repository after the database provider opens its
// connection. HTTP, OpenAPI, Lua, seeders, and Go callers all resolve the same
// catalog and repository.
type ModelsProvider struct {
	*modelprovider.Provider
	app provider.Application
}

// Models returns the application's model catalog provider. Register models
// with model.Define[T](); add options only for overrides tags cannot express.
// `hex make model` inserts new definitions above the hex:models marker.
func Models() *ModelsProvider {
	return &ModelsProvider{Provider: &modelprovider.Provider{}}
}

// Register captures the app event bus and builds the catalog. Model
// definitions are registered in Boot once the database connection exists.
func (p *ModelsProvider) Register(app provider.Application) error {
	p.app = app

	app.Singleton(WidgetRepositoryBinding, func(c *container.Container) (any, error) {
		db, err := container.Make[*sql.DB](c, "db")
		if err != nil {
			return nil, err
		}

		return sqlite.NewWidgetRepository(db)
	})

	return p.Provider.Register(app)
}

// Boot resolves the repository binding and registers the model definitions.
func (p *ModelsProvider) Boot(_ context.Context, app provider.Application) error {
	repo, err := container.Make[widget.Repository](app, WidgetRepositoryBinding)
	if err != nil {
		return err
	}

	return p.Catalog().Register(
		model.Define[widget.Widget](
			model.WithRepository(repo),
			model.WithHooks(widget.Hooks(time.Now, p.emit)),
			widget.PublishAction(repo, time.Now),
		),
		// hex:models
	)
}

func (p *ModelsProvider) emit(event string, data ...any) error {
	if p.app == nil {
		return nil
	}

	return p.app.Emit(event, data...)
}
