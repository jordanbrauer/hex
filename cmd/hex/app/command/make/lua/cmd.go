// Package lua implements `hex make lua`.
package lua

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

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

// exampleFunc is the documented example function every scaffolded module
// starts with. It demonstrates typed arguments, a typed options table decoded
// with Call.OptDecode, and the (value, err) tuple convention.
const exampleFunc = "greet"

// providersMarker is the bare marker line `hex make lua --provider` wires
// above in app/boot.go. It matches the marker `hex init` scaffolds.
const providersMarker = "// hex:providers"

// luaData feeds the lua blueprint and the provider template.
type luaData struct {
	Package       string // Go package directory and Lua module name (payments)
	Module        string // Lua module name; matches Package today
	ModulePath    string // the application's Go module path
	Func          string // example function name (greet)
	FuncType      string // example options struct name (greetOptions)
	FuncPascal    string // exported fragment for the generated test name (Greet)
	OptionsType   string // explicit Teal type for the options table
	ProviderAlias string // alias for <package>/lua/provider (paymentsluaprovider)
}

// New builds the `hex make lua <package>` command.
func New(app *hex.App) *cobra.Command {
	var (
		provider bool
		flags    generator.Flags
	)

	cmd := &cobra.Command{
		Use:     "lua <package>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate a Lua binding package for an existing hex package",
		Long:    long,
		Example: example,
		RunE:    run(app, &provider, &flags),
	}

	cmd.Flags().BoolVar(&provider, "provider", false, "also scaffold <package>/lua/provider and wire it into app/boot.go")
	generator.AddFlags(cmd, &flags)

	return cmd
}

func run(app *hex.App, provider *bool, flags *generator.Flags) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		root, modulePath, err := generator.ProjectRoot()
		if err != nil {
			return err
		}

		pkg := generator.GoPackageName(args[0])
		if pkg == "" {
			return errors.New("package name is empty")
		}

		if !unicode.IsLetter(rune(pkg[0])) {
			return fmt.Errorf("package name %q must start with a letter", pkg)
		}

		data := luaData{
			Package:       pkg,
			Module:        pkg,
			ModulePath:    modulePath,
			Func:          exampleFunc,
			FuncType:      generator.CamelCase(exampleFunc) + "Options",
			FuncPascal:    generator.PascalCase(exampleFunc),
			OptionsType:   "{string:any}",
			ProviderAlias: pkg + "luaprovider",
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

		bootFile := filepath.Join(root, "app", "boot.go")

		if err := preflightProvider(svc, bootFile, data, *provider); err != nil {
			return err
		}

		actions, err := svc.Run(ctx, "lua", root, data, opts)
		if err != nil {
			return err
		}

		if *provider {
			provActions, err := scaffoldProvider(ctx, svc, root, data, opts)
			if err != nil {
				return err
			}

			actions = append(actions, provActions...)

			wireActions, err := wireProvider(svc, bootFile, data, opts, cmd.ErrOrStderr())
			if err != nil {
				return err
			}

			actions = append(actions, wireActions...)
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}

// providerImportPath is the import path of the provider package --provider
// scaffolds.
func providerImportPath(data luaData) string {
	return data.ModulePath + "/" + data.Package + "/lua/provider"
}

// providerInsertion is the registration line --provider writes above
// // hex:providers, comma included so it slots into a Register(...) list.
func providerInsertion(data luaData) string {
	return "&" + data.ProviderAlias + ".Provider{},"
}

// preflightProvider proves --provider can wire app/boot.go before the command
// writes anything. It is a no-op without --provider and for a boot file with no
// marker (wireProvider leaves that file alone and prints the install snippet
// instead). Without the check a single-line app/boot.go — a one-line import
// with no block, or a marker above a one-line Boot — is only discovered by
// WireImportAlias/WireMarker, after the module and provider files are on disk,
// leaving a partial scaffold.
func preflightProvider(svc *generator.Service, bootFile string, data luaData, enabled bool) error {
	if !enabled || !hasMarker(bootFile, providersMarker) {
		return nil
	}

	err := svc.PreflightWire(bootFile, providersMarker, data.ProviderAlias, providerImportPath(data), providerInsertion(data))
	if err != nil {
		return fmt.Errorf("%w; no files were written. Register &%s.Provider{} above %s by hand, or reshape app/boot.go like `hex init` scaffolds (a multi-line import block and Register call)", err, data.ProviderAlias, providersMarker)
	}

	return nil
}

// scaffoldProvider renders <package>/lua/provider/provider.go. It is a direct
// Service.RenderFile rather than a Blueprint Files entry because the file only
// exists when --provider is set, which the static Blueprint model cannot
// express (the same reason make command's --group and make controller's route
// wiring bypass it).
func scaffoldProvider(ctx context.Context, svc *generator.Service, root string, data luaData, opts generator.Options) ([]generator.Action, error) {
	target := filepath.Join(root, data.Package, "lua", "provider", "provider.go")

	act, err := svc.RenderFile(ctx, "templates/lua/provider.go.tmpl", target, data, opts)
	if err != nil {
		return nil, err
	}

	return []generator.Action{act}, nil
}

// wireProvider registers the generated provider in app/boot.go: an aliased
// import (its package is `provider`, which collides with the scaffolded app's
// own app/provider package) plus a registration above the bare
// `// hex:providers` marker. When the marker is absent the file is left alone
// and the install snippet is printed instead of guessing where to patch.
func wireProvider(svc *generator.Service, bootFile string, data luaData, opts generator.Options, snippet io.Writer) ([]generator.Action, error) {
	if !hasMarker(bootFile, providersMarker) {
		printInstallSnippet(snippet, data)

		return []generator.Action{{
			Kind:   "skip",
			Path:   bootFile,
			Detail: "no " + providersMarker + " marker; register " + data.ProviderAlias + ".Provider{} manually",
		}}, nil
	}

	var actions []generator.Action

	act, err := svc.WireImportAlias(bootFile, data.ProviderAlias, providerImportPath(data), opts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	act, err = svc.WireMarker(bootFile, providersMarker, providerInsertion(data), "added "+data.ProviderAlias+".Provider", opts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	return actions, nil
}

// hasMarker reports whether path carries marker as a bare line — the marker
// must be the whole line once surrounding whitespace is trimmed, mirroring
// generator.markerLineIndex. A prose mention of the marker in a doc comment
// does not count, and a missing file has no marker.
func hasMarker(path, marker string) bool {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is the project's app/boot.go under the generator root
	if err != nil {
		return false
	}

	for _, line := range strings.Split(string(source), "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}

	return false
}

// printInstallSnippet writes the manual provider-registration instructions for
// a project whose app/boot.go has no `// hex:providers` marker.
func printInstallSnippet(w io.Writer, data luaData) {
	_, _ = fmt.Fprintf(w, `app/boot.go has no %s marker; register the provider yourself:

	import %s "%s/%s/lua/provider"

	...
	&%s.Provider{},
	...
`, providersMarker, data.ProviderAlias, data.ModulePath, data.Package, data.ProviderAlias)
}
