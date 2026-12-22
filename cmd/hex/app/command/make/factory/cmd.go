// Package factory implements `hex make factory`.
package factory

import (
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	hexerrors "github.com/jordanbrauer/hex/errors"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// New builds the `hex make factory <name>` command.
func New(app *hex.App) *cobra.Command {
	var (
		modelName string
		flags     generator.Flags
	)

	cmd := &cobra.Command{
		Use:     "factory <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate a typed model factory with gofakeit defaults",
		Long:    long,
		Example: example,
		RunE:    run(app, &modelName, &flags),
	}

	cmd.Flags().StringVar(&modelName, "model", "", "model name to generate the factory for (default: inferred from <name>)")
	generator.AddFlags(cmd, &flags)

	return cmd
}

func run(app *hex.App, modelName *string, flags *generator.Flags) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		root, modulePath, err := generator.ProjectRoot()
		if err != nil {
			return err
		}

		name := args[0]
		if err := generator.ValidateName("factory", name); err != nil {
			return err
		}

		opts, err := flags.Options()
		if err != nil {
			return err
		}

		data, err := buildFactoryData(root, modulePath, name, *modelName)
		if err != nil {
			return err
		}

		svc, err := generator.Resolve(app)
		if err != nil {
			return err
		}

		target := filepath.Join(root, "database", "factories", data.File+".go")
		if err := preflight(target, opts); err != nil {
			return err
		}

		actions, err := svc.Run(cmd.Context(), "factory", root, data, opts)
		if err != nil {
			return err
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}

func preflight(target string, opts generator.Options) error {
	if opts.DryRun || opts.Force {
		return nil
	}

	if _, err := os.Stat(target); err == nil {
		return hexerrors.Wrap(nil, generator.ErrTargetExists, "refusing to overwrite %s (use --force)", target)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}
