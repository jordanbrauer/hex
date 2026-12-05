// Package wiki holds the `hex wiki` command group: documentation-site
// tooling built on hex/wiki (ADR-0022). Subpackages carry one command each.
package wiki

import (
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/wiki/build"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/wiki/serve"
)

// New builds the `hex wiki` command group.
func New(app *hex.App) *cobra.Command {
	cmd := new(cobra.Command)

	cmd.Use = "wiki"
	cmd.Short = "Serve and build documentation sites from markdown"

	cmd.AddCommand(
		serve.New(app),
		build.New(app),
	)

	return cmd
}
