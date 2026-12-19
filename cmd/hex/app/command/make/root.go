// Package make holds the `hex make` command group — one subpackage per
// generator (provider, domain, model, migration, adapter, controller,
// frontend, docs, command, lua, auth).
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
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/frontend"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/lua"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/migration"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/model"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/provider"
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
		migration.New(app),
		adapter.New(app),
		controller.New(app),
		frontend.New(app),
		docs.New(app),
		makecommand.New(app),
		lua.New(app),
		makeauth.New(app),
	)

	return cmd
}
