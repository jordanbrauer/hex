package lua

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	hexlog "github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
	luarepl "github.com/jordanbrauer/hex/lua/repl"
	"github.com/jordanbrauer/hex/repl"
)

// AdapterOptions configures a new Adapter.
type AdapterOptions struct {
	// AppName is the application name used in prompts and mode metadata.
	// Defaults to "hex".
	AppName string

	// Mode is the default language when Evaluate receives an empty mode name
	// (single-mode components). The zero value is Teal, matching lua/repl.
	Mode luarepl.Mode
}

// Adapter wraps a shared application Lua environment and the lua/repl
// evaluation/session implementation behind hex/repl's evaluator seams. It owns
// a persistent Teal session (created lazily so it sees every registered type
// stub) and never closes the shared environment.
type Adapter struct {
	env         *hexlua.Environment
	appName     string
	defaultMode luarepl.Mode

	mu       sync.Mutex
	consoles map[luarepl.Mode]*luarepl.Console
}

// NewAdapter wraps env. It does not execute Lua or close env; the caller keeps
// ownership of the shared environment (typically bound by hex/lua/provider).
func NewAdapter(env *hexlua.Environment, opts AdapterOptions) (*Adapter, error) {
	if env == nil {
		return nil, errors.New("repl/lua: cannot adapt a nil Lua environment")
	}

	appName := opts.AppName
	if appName == "" {
		appName = "hex"
	}

	return &Adapter{
		env:         env,
		appName:     appName,
		defaultMode: opts.Mode,
		consoles:    map[luarepl.Mode]*luarepl.Console{},
	}, nil
}

// Evaluate implements repl.Evaluator. mode is a canonical or alias mode name
// ("teal"/"tl", "lua", "fennel"/"fnl"); an empty mode uses the adapter default.
// Lua print output and hex/log output both land in Result.Output; incomplete
// input sets Result.Incomplete; errors are trimmed and prefixed with "error:"
// (Teal errors include the same hint lua/repl displays).
func (a *Adapter) Evaluate(mode, line string) repl.Result {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.env == nil {
		view := errorView("", fmt.Errorf("repl/lua: adapter has no Lua environment"))

		return repl.Result{Err: "error: " + view.String(), Error: view}
	}

	if isExitDirective(line) {
		return repl.Result{Exit: true}
	}

	parsed, err := parseModeName(mode, a.defaultMode)
	if err != nil {
		view := errorView("", err)

		return repl.Result{Err: "error: " + view.String(), Error: view}
	}

	console, err := a.consoleLocked(parsed)
	if err != nil {
		view := errorView("", err)

		return repl.Result{Err: "error: " + view.String(), Error: view}
	}

	var out bytes.Buffer

	// Mirror lua/repl's interactive evaluator: capture print() and hex/log
	// into the same buffer so neither writes to the terminal underneath the
	// Bubble Tea render.
	hexlog.SetOutput(&out)
	defer hexlog.SetOutput(os.Stderr)

	incomplete, evalErr := console.EvalTo(line, &out)
	if incomplete {
		return repl.Result{Incomplete: true}
	}

	output := strings.TrimRight(out.String(), "\n")

	if evalErr != nil {
		// Restore the process log stream before reporting locally so the
		// full traceback and cause reach logs rather than the transcript.
		hexlog.SetOutput(os.Stderr)

		info := hexlua.ErrorInfoOf(evalErr)
		view := errorView("", evalErr)

		logArgs := []any{
			"code", string(info.Code),
			"kind", string(info.Kind),
			"error", info.Message,
			"report", hexlua.Report(evalErr),
			"traceback", hexlua.TracebackOf(evalErr),
		}

		if info.Model != "" {
			logArgs = append(logArgs, "model", info.Model)
		}

		if info.Action != "" {
			logArgs = append(logArgs, "action", info.Action)
		}

		if len(info.Fields) > 0 {
			logArgs = append(logArgs, "fields", info.Fields)
		}

		if len(info.Attrs) > 0 {
			logArgs = append(logArgs, "attrs", info.Attrs)
		}

		if len(info.Details) > 0 {
			logArgs = append(logArgs, "details", info.Details)
		}

		hexlog.Error("repl/lua: evaluation failed", logArgs...)

		errText := "error: " + view.String()

		if parsed == luarepl.ModeTeal {
			if hint := luarepl.TealErrorHint(view.Message); hint != "" {
				errText += "\n" + hint
			}
		}

		return repl.Result{Output: output, Err: errText, Error: view}
	}

	return repl.Result{Output: output}
}

// Reset implements repl.Resetter. It closes the persistent Teal session so
// declarations from previous lines are discarded on the next Teal evaluation.
// Shared Lua/Fennel globals in the application environment are left untouched
// because the environment is shared with the rest of the app.
func (a *Adapter) Reset() error {
	return a.closeConsoles()
}

// Close releases adapter-owned sessions (notably the Teal session's temporary
// type-stub directory). It never closes the shared Lua environment.
func (a *Adapter) Close() error {
	return a.closeConsoles()
}

// closeConsoles closes every cached Console and clears the cache.
func (a *Adapter) closeConsoles() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	var errs []error

	for mode, console := range a.consoles {
		if console == nil {
			continue
		}

		if err := console.Close(); err != nil {
			errs = append(errs, err)
		}

		delete(a.consoles, mode)
	}

	return errors.Join(errs...)
}

// consoleLocked returns the persistent Console for mode, creating it with the
// environment's current Teal type stubs on first use. Callers hold a.mu.
func (a *Adapter) consoleLocked(mode luarepl.Mode) (*luarepl.Console, error) {
	if console := a.consoles[mode]; console != nil {
		return console, nil
	}

	console, err := luarepl.NewConsole(a.env, mode)
	if err != nil {
		return nil, err
	}

	if a.consoles == nil {
		a.consoles = map[luarepl.Mode]*luarepl.Console{}
	}

	a.consoles[mode] = console

	return console, nil
}

// Modes returns the Teal/Lua/Fennel mode entries for repl.Options, using the
// same prompts, aliases, and colors as lua/repl.
func (a *Adapter) Modes() []repl.Mode {
	return luarepl.Modes(a.appName, a.defaultMode)
}

// Completer returns a repl.Completer over the shared environment's globals and
// table members, serialized with evaluation on the adapter's Lua state.
func (a *Adapter) Completer() repl.Completer {
	complete := luarepl.Completer(a.env)

	return func(mode, input string, cursorPos int) ([]repl.Candidate, int) {
		a.mu.Lock()
		defer a.mu.Unlock()

		return complete(mode, input, cursorPos)
	}
}

// LoadHistory reads the persisted history for the adapter's app name using
// lua/repl's on-disk format.
func (a *Adapter) LoadHistory() []string {
	return luarepl.LoadHistory(a.appName)
}

// SaveHistory persists history for the adapter's app name using lua/repl's
// atomic on-disk format.
func (a *Adapter) SaveHistory(history []string) error {
	return luarepl.SaveHistory(a.appName, history)
}

// parseModeName resolves a REPL mode string or alias to a lua/repl Mode.
func parseModeName(name string, fallback luarepl.Mode) (luarepl.Mode, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "":
		return fallback, nil
	case "teal", "tl":
		return luarepl.ModeTeal, nil
	case "lua":
		return luarepl.ModeLua, nil
	case "fennel", "fnl":
		return luarepl.ModeFennel, nil
	default:
		return fallback, fmt.Errorf("unknown mode %q", name)
	}
}

// isExitDirective recognises the same exit keywords as lua/repl's interactive
// evaluator.
func isExitDirective(line string) bool {
	switch strings.TrimSpace(line) {
	case "exit", "quit", ".exit", ".quit":
		return true
	default:
		return false
	}
}
