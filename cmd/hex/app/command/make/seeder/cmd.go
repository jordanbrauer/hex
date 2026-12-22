// Package seeder implements `hex make seeder`.
package seeder

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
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

const seedersMarker = "// hex:seeders"

// seederData feeds the seeder blueprint and DatabaseSeeder wiring.
type seederData struct {
	Name string // PascalCase (Widget)
	File string // snake_case file name (widget_seeder)
}

// New builds the `hex make seeder <name>` command.
func New(app *hex.App) *cobra.Command {
	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "seeder <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate a database seeder and register it with DatabaseSeeder",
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
		if err := generator.ValidateName("seeder", name); err != nil {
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

		data := seederData{
			Name: generator.PascalCase(name),
			File: generator.SnakeCase(name) + "_seeder",
		}

		target := filepath.Join(root, "database", "seeders", data.File+".go")
		dbSeeder := filepath.Join(root, "database", "seeders", "database_seeder.go")

		if err := preflight(target, opts); err != nil {
			return err
		}
		if err := preflightDatabaseSeeder(dbSeeder); err != nil {
			return err
		}

		actions, err := svc.Run(cmd.Context(), "seeder", root, data, opts)
		if err != nil {
			return err
		}

		wiring, err := wireDatabaseSeeder(cmd.Context(), svc, dbSeeder, data, opts)
		actions = append(actions, wiring...)
		if err != nil {
			return err
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}

func preflightDatabaseSeeder(path string) error {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is under the generator project root
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	if !containsMarker(string(source), seedersMarker) {
		return fmt.Errorf("%s has no %s marker; add one before running hex make seeder", path, seedersMarker)
	}

	return nil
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

func wireDatabaseSeeder(
	ctx context.Context,
	svc *generator.Service,
	dbSeeder string,
	data seederData,
	opts generator.Options,
) ([]generator.Action, error) {
	_, statErr := os.Stat(dbSeeder)

	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		act, err := svc.RenderFile(ctx, "templates/init/database_seeder.go.tmpl", dbSeeder, data, opts)
		if err != nil {
			return nil, err
		}

		actions := []generator.Action{act}
		if opts.DryRun {
			return append(actions, generator.Action{
				Kind:   "wire",
				Path:   dbSeeder,
				Detail: fmt.Sprintf("add %sSeeder above %s", data.Name, seedersMarker),
			}), nil
		}

		wired, err := wireChild(svc, dbSeeder, data, opts)
		if err != nil {
			return actions, err
		}

		return append(actions, wired...), nil
	case statErr != nil:
		return nil, fmt.Errorf("stat %s: %w", dbSeeder, statErr)
	}

	if !hasMarker(dbSeeder, seedersMarker) {
		return []generator.Action{{
			Kind:   "skip",
			Path:   dbSeeder,
			Detail: fmt.Sprintf("no %s marker; add (%sSeeder{}).Run(ctx, deps) manually", seedersMarker, data.Name),
		}}, nil
	}

	return wireChild(svc, dbSeeder, data, opts)
}

func wireChild(svc *generator.Service, dbSeeder string, data seederData, opts generator.Options) ([]generator.Action, error) {
	insertion := fmt.Sprintf("if err := (%sSeeder{}).Run(ctx, deps); err != nil {\n\treturn err\n}", data.Name)

	act, err := svc.WireMarker(dbSeeder, seedersMarker, insertion, "added "+data.Name+"Seeder", opts)
	if err != nil {
		return nil, err
	}

	if act == nil {
		return nil, nil
	}

	return []generator.Action{*act}, nil
}

func hasMarker(path, marker string) bool {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is under the generator project root
	if err != nil {
		return false
	}

	return containsMarker(string(source), marker)
}

func containsMarker(source, marker string) bool {
	for _, line := range strings.Split(source, "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}

	return false
}
