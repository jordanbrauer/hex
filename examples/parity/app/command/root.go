// Package command holds the fixture's Cobra command tree.
package command

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cli"
	"github.com/jordanbrauer/hex/container"
	luaprovider "github.com/jordanbrauer/hex/lua/provider"
	"github.com/jordanbrauer/hex/model"
	modelcli "github.com/jordanbrauer/hex/model/cli"
	replprovider "github.com/jordanbrauer/hex/repl/provider"
	webprovider "github.com/jordanbrauer/hex/web/provider"

	"github.com/jordanbrauer/hex/examples/parity/app/provider"
)

// Execute runs the root command.
func Execute(app *hex.App) int {
	return cli.Execute(Root(app))
}

// Root builds the parity command tree, including the model CLI projection
// executed under an admin system context so policies apply uniformly.
func Root(app *hex.App) *cobra.Command {
	root := cli.Root(cli.RootOptions{
		Name:  "parity",
		Short: "parity fixture application",
		App:   app,
	})

	root.AddCommand(
		cli.Version(cli.VersionOptions{App: "parity"}),
		replprovider.Command(app),
		luaprovider.RunCommand(app),
		webprovider.ServeCommand(),
		Seed(app),
	)

	catalog, err := container.Make[*model.Catalog](app, "models")
	if err == nil {
		dispatcher, derr := container.Make[*model.Dispatcher](app, provider.DispatcherBinding)
		if derr == nil {
			_ = modelcli.Mount(root, catalog, modelcli.Options{Dispatcher: dispatcher})
		}
	}

	// CLI invocations run as the system admin principal under the work
	// authorizer so model policies apply uniformly across surfaces.
	base := provider.WithSystemPrincipal(context.Background())
	root.SetContext(cli.WithApp(base, app))

	return root
}
