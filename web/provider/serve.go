package provider

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	hexlog "github.com/jordanbrauer/hex/log"
)

// ServeCommand returns a cobra `serve` command that runs the app as an
// HTTP server in the foreground. Consumer apps mount it under their
// root command; the scaffolder wires it automatically when `hex init
// --web` is used.
//
// The web provider registers *web.Server during hex.App.Bootstrap and
// starts the listener in its Boot phase, so by the time this command's
// RunE fires the server is already accepting connections. RunE
// therefore just blocks until SIGINT or SIGTERM and returns.
//
// RunE does not shut the server down. Graceful drain belongs to
// app.Shutdown, which main must run before the process exits. Keep
// os.Exit out of the function that holds the deferred Shutdown: it
// skips deferred calls.
//
// The command needs nothing from the kernel, so it takes no arguments —
// consumer apps mount it next to repl/provider.Command and
// luaprovider.RunCommand, which do.
func ServeCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP server in the foreground",
		Long: "Blocks until SIGINT or SIGTERM is received, then returns.\n" +
			"Shutdown is the app's job: the web provider drains the server\n" +
			"from hex.App.Shutdown, which main must call before exiting.\n" +
			"Keep os.Exit out of the function that holds the deferred\n" +
			"Shutdown: it skips deferred calls.\n\n" +
			"The web listener is started during app bootstrap (see the\n" +
			"web provider's Boot); this command's only job is to keep\n" +
			"the process alive.",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer cancel()

			hexlog.Info("web: serving (press Ctrl+C to stop)")
			<-ctx.Done()
			hexlog.Info("web: shutdown signalled")

			return nil
		},
	}
}
