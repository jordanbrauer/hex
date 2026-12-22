// Package event implements `hex make event`.
package event

import (
	_ "embed"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// eventData feeds the event blueprint.
type eventData struct {
	Name    string // PascalCase (OrderPlaced)
	Package string // snake_case file name (order_placed)
	Topic   string // dotted event-bus topic (order.placed)
}

// New builds the `hex make event <name>` command.
func New(app *hex.App) *cobra.Command {
	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "event <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate an event payload and topic constant",
		Long:    long,
		Example: example,
		RunE:    run(app, &flags),
	}

	generator.AddFlags(cmd, &flags)

	return cmd
}

func run(app *hex.App, flags *generator.Flags) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		root, _, err := generator.ProjectRoot()
		if err != nil {
			return err
		}

		name := args[0]
		if err := generator.ValidateName("event", name); err != nil {
			return err
		}

		opts, err := flags.Options()
		if err != nil {
			return err
		}

		svc, err := generator.Resolve(app)
		if err != nil {
			return err
		}

		pkg := generator.SnakeCase(name)
		data := eventData{
			Name:    generator.PascalCase(name),
			Package: pkg,
			Topic:   strings.ReplaceAll(pkg, "_", "."),
		}

		actions, err := svc.Run(cmd.Context(), "event", root, data, opts)
		if err != nil {
			return err
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}
