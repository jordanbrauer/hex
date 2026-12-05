// Package site holds the `hex site` command group: documentation-site
// tooling built on hex/site (ADR-0022). Subpackages carry one command each.
package site

import (
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/site/build"
	"github.com/jordanbrauer/hex/cmd/hex/app/command/site/serve"
)

// New builds the `hex site` command group.
func New(app *hex.App) *cobra.Command {
	cmd := new(cobra.Command)

	cmd.Use = "site"
	cmd.Short = "Serve and build documentation sites from markdown"

	cmd.AddCommand(
		serve.New(app),
		build.New(app),
	)

	return cmd
}
