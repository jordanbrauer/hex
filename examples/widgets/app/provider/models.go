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

// ModelsProvider registers the application's model catalog and constructs the
// modelsql-backed SQLite repository after the database provider opens its
// connection. HTTP, OpenAPI, Lua, and Go callers all resolve the same catalog
// and repository.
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

	return p.Provider.Register(app)
}

// Boot resolves the *sql.DB opened by the database provider, wires the
// modelsql repository, and registers the model definitions.
func (p *ModelsProvider) Boot(_ context.Context, app provider.Application) error {
	db, err := container.Make[*sql.DB](app, "db")
	if err != nil {
		return err
	}

	repo, err := sqlite.NewWidgetRepository(db)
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
