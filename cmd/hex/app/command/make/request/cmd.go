// Package request implements `hex make request`.
package request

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

// requestData feeds the request blueprint.
type requestData struct {
	Name     string // PascalCase (CreateUser)
	Package  string // snake_case file name (create_user)
	Variable string // camelCase schema name (createUser)
}

// New builds the `hex make request <name>` command.
func New(app *hex.App) *cobra.Command {
	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "request <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate a validated request payload",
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
		if err := generator.ValidateName("request", name); err != nil {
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

		data := requestData{
			Name:     generator.PascalCase(name),
			Package:  generator.SnakeCase(name),
			Variable: generator.CamelCase(name),
		}

		actions, err := svc.Run(cmd.Context(), "request", root, data, opts)
		if err != nil {
			return err
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}
