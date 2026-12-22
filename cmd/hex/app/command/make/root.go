// Package make holds the `hex make` command group — one subpackage per
// generator (provider, domain, model, migration, adapter, controller,
// middleware, event, listener, job, policy, request, test, frontend, docs,
// command, lua, auth, factory, seeder).
package make

import (
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/adapter"
	makeauth "github.com/jordanbrauer/hex/cmd/hex/app/command/make/auth"
	makecommand "github.com/jordanbrauer/hex/cmd/hex/app/command/make/command"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/controller"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/docs"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/domain"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/event"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/factory"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/frontend"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/job"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/listener"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/lua"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/middleware"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/migration"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/model"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/policy"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/provider"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/request"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/seeder"
	maketest "github.com/jordanbrauer/hex/cmd/hex/app/command/make/test"
)

// New builds the `hex make` command group.
func New(app *hex.App) *cobra.Command {
	cmd := new(cobra.Command)

	cmd.Use = "make"
	cmd.Short = "Generate correctly-placed, correctly-wired code for a hex project"

	cmd.AddCommand(
		provider.New(app),
		domain.New(app),
		model.New(app),
		factory.New(app),
		seeder.New(app),
		migration.New(app),
		adapter.New(app),
		controller.New(app),
		frontend.New(app),
		docs.New(app),
		makecommand.New(app),
		lua.New(app),
		makeauth.New(app),
		middleware.New(app),
		event.New(app),
		listener.New(app),
		job.New(app),
		policy.New(app),
		request.New(app),
		maketest.New(app),
	)

	return cmd
}
