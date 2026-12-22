// Package test implements `hex make test`.
package test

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

// testData feeds the test blueprint.
type testData struct {
	Name       string // PascalCase Test suffix (User)
	Package    string // snake_case file name (user)
	ModulePath string
}

// New builds the `hex make test <name>` command.
func New(app *hex.App) *cobra.Command {
	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "test <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate a black-box kernel test",
		Long:    long,
		Example: example,
		RunE:    run(app, &flags),
	}

	generator.AddFlags(cmd, &flags)

	return cmd
}

func run(app *hex.App, flags *generator.Flags) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		root, modulePath, err := generator.ProjectRoot()
		if err != nil {
			return err
		}

		name := args[0]
		if err := generator.ValidateName("test", name); err != nil {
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

		data := testData{
			Name:       generator.PascalCase(name),
			Package:    generator.SnakeCase(name),
			ModulePath: modulePath,
		}

		actions, err := svc.Run(cmd.Context(), "test", root, data, opts)
		if err != nil {
			return err
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}
