// Package model implements `hex make model`.
package model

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

// New builds the `hex make model <name>` command.
func New(app *hex.App) *cobra.Command {
	var (
		cfg       modelConfig
		makeFlags generator.Flags
	)

	cmd := &cobra.Command{
		Use:     "model <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate a model package, raw SQL migration, catalog wiring, and optional SQL adapter",
		Long:    long,
		Example: example,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg.DialectSet = cmd.Flags().Changed("dialect")

			return run(cmd, app, args[0], cfg, &makeFlags)
		},
	}

	cmd.Flags().StringArrayVar(&cfg.Fields, "field", nil, "field declaration name:type[:rules] (repeatable; types: string, int, int64, float64, bool, time, bytes; suffix ? for nullable)")
	cmd.Flags().StringArrayVar(&cfg.Relations, "relation", nil, "relation declaration field:kind[:target[:pivot]] (repeatable; kinds: belongs_to, has_many, many_to_many)")
	cmd.Flags().StringVar(&cfg.Table, "table", "", "override the table name (default: plural snake_case of the model name)")
	cmd.Flags().StringVar(&cfg.Adapter, "adapter", "", "also generate a SQL adapter: sqlite, postgres, or none")
	cmd.Flags().StringVar(&cfg.Dialect, "dialect", "sqlite", "SQL dialect for migrations: sqlite or postgres")
	cmd.Flags().BoolVar(&cfg.Migration, "migration", true, "generate raw SQL up/down migrations")
	generator.AddFlags(cmd, &makeFlags)

	return cmd
}

// run executes one model generation.
func run(cmd *cobra.Command, app *hex.App, name string, cfg modelConfig, makeFlags *generator.Flags) error {
	root, modulePath, err := generator.ProjectRoot()
	if err != nil {
		return err
	}

	data, err := buildModelData(name, modulePath, root, cfg)
	if err != nil {
		return err
	}

	opts, err := makeFlags.Options()
	if err != nil {
		return err
	}

	svc, err := generator.Resolve(app)
	if err != nil {
		return err
	}

	if err := preflight(svc, root, data, opts); err != nil {
		return err
	}

	actions, err := scaffold(cmd.Context(), svc, root, data, opts, cmd.ErrOrStderr())
	if err != nil {
		return err
	}

	return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, makeFlags.Format)
}
