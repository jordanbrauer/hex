// Package lua implements `hex make lua`.
package lua

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

// commandsMarker is the bare marker line `make lua` mounts LuaGen(root) above
// in app/command/root.go. It matches the marker `hex init` scaffolds and the
// one `hex make command` wires.
const commandsMarker = "// hex:commands"

// luaModulesMarker is the bare marker line the application catalogue carries
// for its own entries. `make lua` inserts new gen.Entry values above it.
const luaModulesMarker = "// hex:lua-modules"

// luaData feeds the lua blueprint, the catalogue, and the gen command
// templates.
type luaData struct {
	Package       string // Go package directory and Lua module name (payments)
	Module        string // Lua module name; matches Package today
	ModulePath    string // the application's Go module path
	Func          string // example function name (greet)
	FuncType      string // example options struct name (greetOptions)
	FuncPascal    string // exported fragment for the generated test name (Greet)
	OptionsType   string // explicit Teal type for the options table
	ProviderAlias string // alias for <package>/lua/provider (paymentsluaprovider)
	CatalogAlias  string // alias for <package>/lua in app/lua/catalog.go (paymentslua)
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
			CatalogAlias:  pkg + "lua",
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
		rootFile := filepath.Join(root, "app", "command", "root.go")
		catalogFile := filepath.Join(root, "app", "lua", "catalog.go")

		if err := preflight(svc, data, *provider, bootFile, rootFile, catalogFile); err != nil {
			return err
		}

		actions, err := svc.Run(ctx, "lua", root, data, opts)
		if err != nil {
			return err
		}

		appActions, err := scaffoldApp(ctx, svc, root, data, opts, cmd.ErrOrStderr())
		if err != nil {
			return err
		}

		actions = append(actions, appActions...)

		if *provider {
			provActions, err := scaffoldModuleProvider(ctx, svc, root, bootFile, data, opts, cmd.ErrOrStderr())
			if err != nil {
				return err
			}

			actions = append(actions, provActions...)
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}

// scaffoldApp writes the application side of the generator: the catalogue entry
// in app/lua/catalog.go, the gen command file, and its mount in
// app/command/root.go.
func scaffoldApp(ctx context.Context, svc *generator.Service, root string, data luaData, opts generator.Options, snippet io.Writer) ([]generator.Action, error) {
	catalogActions, err := scaffoldCatalog(ctx, svc, filepath.Join(root, "app", "lua", "catalog.go"), data, opts, snippet)
	if err != nil {
		return nil, err
	}

	genActions, err := scaffoldLuaGen(ctx, svc, root, data, opts)
	if err != nil {
		return nil, err
	}

	wireActions, err := wireLuaGen(svc, filepath.Join(root, "app", "command", "root.go"), opts, snippet)
	if err != nil {
		return nil, err
	}

	actions := slices.Concat(catalogActions, genActions, wireActions)

	return actions, nil
}

// scaffoldModuleProvider writes the module's provider package and registers it
// in app/boot.go.
func scaffoldModuleProvider(ctx context.Context, svc *generator.Service, root, bootFile string, data luaData, opts generator.Options, snippet io.Writer) ([]generator.Action, error) {
	provActions, err := scaffoldProvider(ctx, svc, root, data, opts)
	if err != nil {
		return nil, err
	}

	wireActions, err := wireProvider(svc, bootFile, data, opts, snippet)
	if err != nil {
		return nil, err
	}

	return slices.Concat(provActions, wireActions), nil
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

// preflight proves every wiring this run performs lands in a file that can take
// it, before any file is written: the provider registration in app/boot.go
// (--provider), the gen command mount in app/command/root.go, and the catalogue
// entry in an existing app/lua/catalog.go. It runs the exact
// WireImportAlias/WireMarker transformations against an in-memory copy. Without
// it a single-line file — a one-line import with no block, or a marker above a
// one-line declaration — is only discovered while wiring, after the module and
// provider files are on disk, leaving a partial scaffold.
//
// A missing file or marker is not a failure: that wiring degrades to a printed
// snippet instead, exactly like --provider's boot-file handling.
func preflight(svc *generator.Service, data luaData, provider bool, bootFile, rootFile, catalogFile string) error {
	if provider && hasMarker(bootFile, providersMarker) {
		err := svc.PreflightWire(bootFile, providersMarker, data.ProviderAlias, providerImportPath(data), providerInsertion(data))
		if err != nil {
			return fmt.Errorf("%w; no files were written. Register &%s.Provider{} above %s by hand, or reshape app/boot.go like `hex init` scaffolds (a multi-line import block and Register call)", err, data.ProviderAlias, providersMarker)
		}
	}

	if hasMarker(rootFile, commandsMarker) {
		err := svc.PreflightWire(rootFile, commandsMarker, "", "", luaGenInsertion())
		if err != nil {
			return fmt.Errorf("%w; no files were written. Mount LuaGen(root) above %s by hand, or reshape app/command/root.go with a multi-line root.AddCommand call", err, commandsMarker)
		}
	}

	if hasMarker(catalogFile, luaModulesMarker) {
		err := svc.PreflightWire(catalogFile, luaModulesMarker, data.CatalogAlias, catalogImportPath(data), catalogEntryInsertion(data))
		if err != nil {
			return fmt.Errorf("%w; no files were written. Add the %s entry above %s in app/lua/catalog.go by hand", err, data.CatalogAlias, luaModulesMarker)
		}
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

// catalogImportPath is the import path of the binding package a catalogue
// entry references.
func catalogImportPath(data luaData) string {
	return data.ModulePath + "/" + data.Package + "/lua"
}

// catalogEntryInsertion is the catalogue entry `make lua` adds above
// // hex:lua-modules. The multi-line shape and indentation match the entry the
// catalogue template writes on the first run, so a scaffolded catalogue and a
// wired one are identical gofmt output.
func catalogEntryInsertion(data luaData) string {
	return strings.Join(indentLines(catalogEntryLines(data), "\t\t"), "\n")
}

// catalogEntryLines returns the entry's lines with their indentation relative
// to the gen.Entry line, so the marker insertion and the printed snippet can
// indent the same block differently.
func catalogEntryLines(data luaData) []string {
	alias := data.CatalogAlias

	return []string{
		"gen.Entry{",
		"\tModule: func() *lua.Module { return " + alias + ".New(" + alias + ".Bindings{}) },",
		"\tTarget: \"" + data.Package + "/lua/" + data.Module + ".d.tl\",",
		"},",
	}
}

// indentLines prefixes every line with indent.
func indentLines(lines []string, indent string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = indent + line
	}

	return out
}

// luaGenInsertion is the mount line `make lua` writes above // hex:commands.
func luaGenInsertion() string { return "LuaGen(root)," }

// scaffoldCatalog creates app/lua/catalog.go on the first run and, on later
// runs, appends the module's entry above // hex:lua-modules with an aliased
// import. The alias is forced: the catalogue already imports hex/lua for the
// *lua.Module type, so a binding package named `lua` cannot be imported under
// its own name.
//
// The file is created once and never overwritten (even with --force), so a
// second `make lua <package>` adds to the catalogue instead of discarding the
// entries already there. A catalogue without the marker is left alone and the
// snippet is printed, like a boot file without // hex:providers.
func scaffoldCatalog(ctx context.Context, svc *generator.Service, catalogFile string, data luaData, opts generator.Options, snippet io.Writer) ([]generator.Action, error) {
	_, statErr := os.Stat(catalogFile)

	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		act, err := svc.RenderFile(ctx, "templates/lua/catalog.go.tmpl", catalogFile, data, opts)
		if err != nil {
			return nil, err
		}

		return []generator.Action{act}, nil
	case statErr != nil:
		return nil, fmt.Errorf("stat %s: %w", catalogFile, statErr)
	}

	if !hasMarker(catalogFile, luaModulesMarker) {
		printCatalogSnippet(snippet, data)

		return []generator.Action{{
			Kind:   "skip",
			Path:   catalogFile,
			Detail: "no " + luaModulesMarker + " marker; add the entry manually",
		}}, nil
	}

	var actions []generator.Action

	act, err := svc.WireImportAlias(catalogFile, data.CatalogAlias, catalogImportPath(data), opts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	act, err = svc.WireMarker(catalogFile, luaModulesMarker, catalogEntryInsertion(data), "added "+data.CatalogAlias, opts)
	if err != nil {
		return actions, err
	}

	if act != nil {
		actions = append(actions, *act)
	}

	return actions, nil
}

// scaffoldLuaGen writes app/command/lua_gen.go once. It is created with the
// catalogue and never rewritten: it is application code, so an existing one
// may have been edited.
func scaffoldLuaGen(ctx context.Context, svc *generator.Service, root string, data luaData, opts generator.Options) ([]generator.Action, error) {
	target := filepath.Join(root, "app", "command", "lua_gen.go")

	_, statErr := os.Stat(target)

	switch {
	case statErr == nil:
		return []generator.Action{{Kind: "skip", Path: target, Detail: "exists; kept"}}, nil
	case !errors.Is(statErr, fs.ErrNotExist):
		return nil, fmt.Errorf("stat %s: %w", target, statErr)
	}

	act, err := svc.RenderFile(ctx, "templates/lua/command_gen.go.tmpl", target, data, opts)
	if err != nil {
		return nil, err
	}

	return []generator.Action{act}, nil
}

// wireLuaGen mounts the application's gen command above // hex:commands. A
// root file without the marker is left alone and the mount snippet is printed,
// the same way --provider treats a boot file without // hex:providers.
func wireLuaGen(svc *generator.Service, rootFile string, opts generator.Options, snippet io.Writer) ([]generator.Action, error) {
	if !hasMarker(rootFile, commandsMarker) {
		printGenSnippet(snippet)

		return []generator.Action{{
			Kind:   "skip",
			Path:   rootFile,
			Detail: "no " + commandsMarker + " marker; mount LuaGen(root) manually",
		}}, nil
	}

	act, err := svc.WireMarker(rootFile, commandsMarker, luaGenInsertion(), "added gen lua", opts)
	if err != nil {
		return nil, err
	}

	if act == nil {
		return nil, nil
	}

	return []generator.Action{*act}, nil
}

// printCatalogSnippet writes the manual catalogue-entry instructions for a
// project whose app/lua/catalog.go carries no // hex:lua-modules marker.
func printCatalogSnippet(w io.Writer, data luaData) {
	_, _ = fmt.Fprintf(w, `app/lua/catalog.go has no %s marker; add the %s entry yourself:

	import %s %q

	...
%s
	...
`, luaModulesMarker, data.CatalogAlias, data.CatalogAlias, catalogImportPath(data), strings.Join(indentLines(catalogEntryLines(data), "\t"), "\n"))
}

// printGenSnippet writes the manual gen-command mount instructions for a
// project whose app/command/root.go carries no // hex:commands marker.
func printGenSnippet(w io.Writer) {
	_, _ = fmt.Fprintf(w, `app/command/root.go has no %s marker; mount the generator yourself:

	root.AddCommand(
		LuaGen(root),
	)
`, commandsMarker)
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
