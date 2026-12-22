// Package listener implements `hex make listener`.
package listener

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

const (
	providersMarker = "// hex:providers"
	eventsMarker    = "// hex:events"
	eventsProvider  = "&provider.Events{},"
)

// listenerData feeds the listener blueprint, the events provider, and wiring.
type listenerData struct {
	Name       string // PascalCase (OrderPlaced)
	Package    string // snake_case file name (order_placed)
	Topic      string // dotted event-bus topic (order.placed)
	ModulePath string
}

// New builds the `hex make listener <name>` command.
func New(app *hex.App) *cobra.Command {
	var flags generator.Flags

	cmd := &cobra.Command{
		Use:     "listener <name>",
		Args:    cobra.ExactArgs(1),
		Short:   "Generate an event listener and wire it into the event bus",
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
		if err := generator.ValidateName("listener", name); err != nil {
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
		data := listenerData{
			Name:       generator.PascalCase(name),
			Package:    pkg,
			Topic:      strings.ReplaceAll(pkg, "_", "."),
			ModulePath: modulePath,
		}

		ctx := cmd.Context()
		bootFile := filepath.Join(root, "app", "boot.go")
		eventsFile := filepath.Join(root, "app", "provider", "events.go")
		listenerFile := filepath.Join(root, "app", "listener", data.Package+".go")
		importPath := modulePath + "/app/listener"
		insertion := fmt.Sprintf("listener.%s(app)", data.Name)

		if err := preflight(svc, bootFile, eventsFile, listenerFile, data, insertion, opts); err != nil {
			return err
		}

		actions, err := svc.Run(ctx, "listener", root, data, opts)
		if err != nil {
			return err
		}

		eventActions, err := wireEvents(ctx, svc, eventsFile, importPath, insertion, data, opts)
		actions = append(actions, eventActions...)
		if err != nil {
			return err
		}

		if act, err := svc.WireMarker(bootFile, providersMarker, eventsProvider, "added provider.Events", opts); err != nil {
			return err
		} else if act != nil {
			actions = append(actions, *act)
		}

		return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
	}
}

func preflight(
	svc *generator.Service,
	bootFile, eventsFile, listenerFile string,
	data listenerData,
	insertion string,
	opts generator.Options,
) error {
	if !hasMarker(bootFile, providersMarker) {
		return fmt.Errorf("%s has no %s marker; register provider.Events() manually", bootFile, providersMarker)
	}

	if err := svc.PreflightWire(bootFile, providersMarker, "", "", eventsProvider); err != nil {
		return err
	}

	_, statErr := os.Stat(eventsFile)
	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		// The events provider template will create the marker and first listener.
	case statErr != nil:
		return fmt.Errorf("stat %s: %w", eventsFile, statErr)
	default:
		if !hasMarker(eventsFile, eventsMarker) {
			return fmt.Errorf("%s has no %s marker; add listener.%s(app) manually", eventsFile, eventsMarker, data.Name)
		}

		if err := svc.PreflightWire(eventsFile, eventsMarker, "", data.ModulePath+"/app/listener", insertion); err != nil {
			return err
		}
	}

	if !opts.DryRun && !opts.Force {
		if _, err := os.Stat(listenerFile); err == nil {
			return hexerrors.Wrap(nil, generator.ErrTargetExists, "refusing to overwrite %s (use --force)", listenerFile)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat %s: %w", listenerFile, err)
		}
	}

	return nil
}

func wireEvents(
	ctx context.Context,
	svc *generator.Service,
	eventsFile, importPath, insertion string,
	data listenerData,
	opts generator.Options,
) ([]generator.Action, error) {
	_, statErr := os.Stat(eventsFile)
	if errors.Is(statErr, fs.ErrNotExist) {
		act, err := svc.RenderFile(ctx, "templates/listener/events.go.tmpl", eventsFile, data, opts)
		if err != nil {
			return nil, err
		}

		return []generator.Action{act}, nil
	}

	if statErr != nil {
		return nil, fmt.Errorf("stat %s: %w", eventsFile, statErr)
	}

	var actions []generator.Action

	if act, err := svc.WireImport(eventsFile, importPath, opts); err != nil {
		return actions, err
	} else if act != nil {
		actions = append(actions, *act)
	}

	if act, err := svc.WireMarker(eventsFile, eventsMarker, insertion, "added listener."+data.Name, opts); err != nil {
		return actions, err
	} else if act != nil {
		actions = append(actions, *act)
	}

	return actions, nil
}

func hasMarker(path, marker string) bool {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is under the generator project root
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
