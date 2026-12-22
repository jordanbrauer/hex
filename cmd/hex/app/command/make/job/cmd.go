// Package job implements `hex make job`.
package job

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

// jobData feeds the job blueprint.
type jobData struct {
	Name    string // PascalCase (SendEmail)
	Package string // snake_case file name (send_email)
	Topic   string // dotted job name (send.email)
}

// New builds the `hex make job <name>` command.
func New(app *hex.App) *cobra.Command {
	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "job <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate a typed queued job handler",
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
		if err := generator.ValidateName("job", name); err != nil {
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
		data := jobData{
			Name:    generator.PascalCase(name),
			Package: pkg,
			Topic:   strings.ReplaceAll(pkg, "_", "."),
		}

		actions, err := svc.Run(cmd.Context(), "job", root, data, opts)
		if err != nil {
			return err
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}
