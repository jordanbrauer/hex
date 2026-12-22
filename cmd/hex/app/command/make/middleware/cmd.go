// Package middleware implements `hex make middleware`.
package middleware

import (
	_ "embed"
	"fmt"
	"path/filepath"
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

const routesMarker = "// hex:routes"

// middlewareData feeds the middleware blueprint and route wiring.
type middlewareData struct {
	Name       string // PascalCase (RequestID)
	Package    string // snake_case file/import name (request_id)
	ModulePath string
}

// New builds the `hex make middleware <name>` command.
func New(app *hex.App) *cobra.Command {
	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "middleware <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate an HTTP middleware and wire it into the web server",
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
		if err := generator.ValidateName("middleware", name); err != nil {
			return err
		}

		data := middlewareData{
			Name:       generator.PascalCase(name),
			Package:    generator.SnakeCase(name),
			ModulePath: modulePath,
		}

		opts, err := flags.Options()
		if err != nil {
			return err
		}

		svc, err := generator.Resolve(app)
		if err != nil {
			return err
		}

		ctx := cmd.Context()
		routesFile := filepath.Join(root, "app", "provider", "routes.go")
		importPath := modulePath + "/app/middleware"
		insertion := fmt.Sprintf("e.Use(middleware.%s())", data.Name)

		if err := svc.PreflightWire(routesFile, routesMarker, "", importPath, insertion); err != nil {
			return err
		}

		actions, err := svc.Run(ctx, "middleware", root, data, opts)
		if err != nil {
			return err
		}

		if act, err := svc.WireImport(routesFile, importPath, opts); err != nil {
			return err
		} else if act != nil {
			actions = append(actions, *act)
		}

		if act, err := svc.WireMarker(routesFile, routesMarker, insertion, "added middleware."+data.Name, opts); err != nil {
			return err
		} else if act != nil {
			actions = append(actions, *act)
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}
