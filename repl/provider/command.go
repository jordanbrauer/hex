package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/container"
	luarepl "github.com/jordanbrauer/hex/lua/repl"
	"github.com/jordanbrauer/hex/repl"
)

// Command returns the cobra `repl` command for app. The command resolves the
// REPL surface service bound by Provider.Register and runs the embeddable
// hex/repl component with the service's adapter, modes, hooks, commands, HUD,
// keymaps, and optional model catalog. Piped/non-TTY input keeps the plain
// scripted loop for automation.
//
// Generated apps mount it explicitly in app/command/root.go after registering
// provider.Repl() in app/boot.go:
//
//	root.AddCommand(replprovider.Command(app))
//
// Mode selection precedence (highest to lowest):
//  1. --mode flag on the command (`teal`/`tl`, `lua`, `fennel`/`fnl`)
//  2. repl.mode in the app config (a scaffold ships "fennel")
//  3. Teal (code fallback when no mode is configured)
func Command(app *hex.App) *cobra.Command {
	var overrideMode string

	cmd := &cobra.Command{
		Use:   "repl",
		Short: "Interactive REPL wired to the app container",
		Long: "Opens an interactive Teal, Lua or Fennel REPL against\n" +
			"the app's shared Lua environment. The mode comes from\n" +
			"--mode, then repl.mode in the config (a scaffold ships\n" +
			"\"fennel\"), then the Teal code fallback. Every module\n" +
			"registered by framework and consumer providers is available\n" +
			"via require(). The default view is a compact inline prompt;\n" +
			"Ctrl+O toggles the full-screen layout and HUD, Ctrl+B toggles\n" +
			"the hidden model/action browser panel in full view, and Ctrl+R\n" +
			"searches command history in reverse. In full view, typing a\n" +
			"completable token opens a completion popup (Tab/Shift+Tab or\n" +
			"Up/Down select, Enter accepts, Esc dismisses).\n\n" +
			"Exit with Ctrl+D, \"exit\", or \"quit\".",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := resolveService(app)
			if err != nil {
				return err
			}

			return runCommand(cmd, service, overrideMode)
		},
	}

	cmd.Flags().StringVar(&overrideMode, "mode", "", "override configured mode: teal (tl) | lua | fennel (fnl)")

	return cmd
}

// resolveService resolves the *Service bound by Provider.Register.
func resolveService(app *hex.App) (*Service, error) {
	if app == nil {
		return nil, errors.New("repl: nil app")
	}

	service, err := container.Make[*Service](app.Container(), DefaultBinding)
	if err != nil {
		return nil, fmt.Errorf("repl: resolve repl provider service: %w", err)
	}

	if service == nil {
		return nil, errors.New("repl: repl provider service is nil")
	}

	return service, nil
}

// runCommand runs the interactive component on a TTY or the scripted loop for
// piped input.
func runCommand(cmd *cobra.Command, service *Service, overrideMode string) error {
	if !service.Booted() {
		return errors.New("repl: REPL service is not booted")
	}

	if !interactiveInput(cmd.InOrStdin()) {
		return runScripted(cmd, service, overrideMode)
	}

	opts, err := service.ComponentOptions(overrideMode)
	if err != nil {
		return err
	}

	model := repl.New(opts)

	if adapter := service.Adapter(); adapter != nil {
		model = model.SetHistory(adapter.LoadHistory())
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	finalModel, err := tea.NewProgram(
		model,
		tea.WithInput(cmd.InOrStdin()),
		tea.WithOutput(cmd.OutOrStdout()),
		tea.WithContext(ctx),
	).Run()

	if adapter := service.Adapter(); adapter != nil {
		if fm, ok := finalModel.(repl.Model); ok {
			_ = adapter.SaveHistory(fm.History())
		}
	}

	return err
}

// runScripted runs lua/repl's plain-text loop for pipes, tests, and other
// non-TTY callers.
func runScripted(cmd *cobra.Command, service *Service, overrideMode string) error {
	mode := service.Mode()
	if parsed, ok := parseMode(overrideMode); ok {
		mode = parsed
	}

	return luarepl.Run(luarepl.Options{
		Mode:    toLuaMode(mode),
		In:      cmd.InOrStdin(),
		Out:     cmd.OutOrStdout(),
		ErrOut:  cmd.ErrOrStderr(),
		AppName: service.AppName(),
		Banner:  service.Banner(),
		Env:     service.Env(),
	})
}

// interactiveInput reports whether r is a terminal file.
func interactiveInput(r io.Reader) bool {
	file, ok := r.(*os.File)
	if !ok {
		return false
	}

	return isatty.IsTerminal(file.Fd())
}
