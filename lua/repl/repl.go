// Package repl provides an interactive Read-Eval-Print Loop for
// Teal, Lua and Fennel sources, wired to a caller-provided *lua.Environment.
//
// The framework's `hex repl` CLI uses this against the CLI's own
// kernel. Scaffolded applications use it against their container's
// shared environment, so every Lua module registered by framework
// providers (db, cache, config, disk, env, errors, events, i18n, log, policy,
// queue, search, site, ai, ...) and by consumer providers (domain
// services) is available at the prompt — the Tinker / Rails console /
// Phoenix IEx pattern for hex apps.
//
// Teal mode uses a persistent tl.init_env so declarations on one
// line remain visible on subsequent lines (see hex/lua/teal.Session).
// Locals still die with their chunk (standard Lua semantics); use
// `global x: T = v` to declare persistent Teal variables.
//
// Evaluation failures render as compact canonical error views carrying code,
// kind, message, fields, and public attrs/details; the full local report,
// cause, and traceback are logged rather than printed into the transcript.
package repl

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	lua "github.com/yuin/gopher-lua"

	hexlog "github.com/jordanbrauer/hex/log"
	hexlua "github.com/jordanbrauer/hex/lua"
	"github.com/jordanbrauer/hex/lua/teal"
	"github.com/jordanbrauer/hex/repl"
)

// Mode selects the language the REPL evaluates.
type Mode int

const (
	// ModeTeal evaluates input as Teal. This is the zero value and the
	// fallback when no mode is configured — Teal's type-checker catches
	// typos and mistakes in interactive sessions, and Teal source falls
	// through to Lua for expressions that don't need typing.
	ModeTeal Mode = iota

	// ModeLua evaluates input as plain Lua. Looser semantics; no
	// type-checker; implicit globals allowed. Prefer for quick
	// prototyping when Teal's strictness gets in the way.
	ModeLua

	// ModeFennel evaluates input as Fennel — the Lisp-flavoured Lua
	// dialect. Balanced parens, macros, no static type layer.
	ModeFennel
)

// String returns the full mode name used in the banner
// ("teal", "lua", "fennel"). For the short prompt tag, see
// Short().
func (m Mode) String() string {
	switch m {
	case ModeLua:
		return "lua"
	case ModeFennel:
		return "fennel"
	default:
		return "teal"
	}
}

// Short returns the abbreviated mode tag used in the prompt:
// "tl" / "lua" / "fnl". Lua stays spelled out since it's already
// three letters and the standard file extension.
func (m Mode) Short() string {
	switch m {
	case ModeLua:
		return "lua"
	case ModeFennel:
		return "fnl"
	default:
		return "tl"
	}
}

// toLanguage returns the hex/lua.Language equivalent of a REPL Mode.
func (m Mode) toLanguage() hexlua.Language {
	switch m {
	case ModeLua:
		return hexlua.Lua
	case ModeFennel:
		return hexlua.Fennel
	default:
		return hexlua.Teal
	}
}

// Options configures a REPL run.
type Options struct {
	// Mode selects the language: Teal (the zero value and the fallback
	// when no mode is configured), Lua, or Fennel.
	Mode Mode

	// In, Out, ErrOut are the REPL's I/O streams. Any zero value
	// falls back to the process's os.Stdin/os.Stdout/os.Stderr via
	// the caller; the package does not open OS fds on its own.
	In     io.Reader
	Out    io.Writer
	ErrOut io.Writer

	// AppName appears in the prompt: "<AppName>(teal)> ". Defaults
	// to "hex". Set to your app's binary name (e.g. "myapp") for the
	// scaffolded app REPL.
	AppName string

	// Banner is an optional extra line printed after the standard
	// banner. Callers can use it to warn about the current
	// environment ("connected to PRODUCTION") or advertise available
	// modules.
	Banner string

	// Env, if non-nil, is the hex/lua.Environment the REPL should
	// evaluate against. When nil, Run creates a bare environment.
	// The framework CLI (`hex repl`) passes nil; app-scoped REPLs
	// pass the container's shared environment so registered modules
	// are available.
	Env *hexlua.Environment

	// Interactive selects between the two REPL loops:
	//
	//   false (default) — bufio.Scanner over In/Out/ErrOut. No
	//     terminal features; suitable for pipes, tests, and any
	//     non-TTY caller.
	//
	//   true — Bubble Tea program via hex/repl,
	//     giving arrow-key editing, command history, styled
	//     output, and a scrollable viewport. Requires a real TTY;
	//     the caller is responsible for detecting one (typically
	//     via golang.org/x/term or mattn/go-isatty on os.Stdin).
	Interactive bool
}

// Eval evaluates one line against env in mode, for hosts embedding a
// console — a TUI pane, a socket endpoint — without Run's interactive
// loop. Lua print() output and expression results (tables rendered
// via the same tabulate grid the REPL uses) land in output, in order.
// incomplete reports syntactically unfinished input (an unclosed
// block, paren, or table) that the host should buffer and resubmit
// joined with the next line; output and err are empty in that case.
// Errors come back trimmed of gopher-lua's stack traceback, one-liner
// style, matching the interactive loop.
//
// Teal evaluates sessionless — declarations do not persist across
// lines. Hosts wanting Run-equivalent cross-line persistence use
// NewConsole instead.
func Eval(env *hexlua.Environment, mode Mode, line string) (output string, incomplete bool, err error) {
	return eval(env, nil, mode, line)
}

// Console is a persistent embedded evaluation session: Eval with the
// same cross-line state Run's interactive loop keeps. Fennel and Lua
// persistence comes from the shared environment itself (globals
// survive, chunk-locals die — standard Lua semantics, identical to
// Run); Teal additionally gets a persistent tl session, with the
// environment's registered type stubs propagated and each typed
// module pre-declared as a global, exactly as Run sets up.
//
// Close releases the Teal session. The environment is the caller's —
// Console never closes it.
type Console struct {
	env     *hexlua.Environment
	mode    Mode
	session *teal.Session
}

// NewConsole builds a Console over env in mode. Teal mode loads the
// tl compiler and mints the persistent session up front; Fennel and
// Lua need no extra state.
func NewConsole(env *hexlua.Environment, mode Mode) (*Console, error) {
	console := &Console{env: env, mode: mode}

	if mode != ModeTeal {
		return console, nil
	}

	if err := teal.Load(env.L); err != nil {
		return nil, fmt.Errorf("repl: load teal: %w", err)
	}

	session, err := teal.NewSession(env.L)
	if err != nil {
		return nil, fmt.Errorf("repl: teal session: %w", err)
	}

	types := env.Types()
	for name, source := range types {
		if err := session.AddTypeStub(name, source); err != nil {
			_ = session.Close()

			return nil, fmt.Errorf("repl: register type %q: %w", name, err)
		}
	}

	if err := preloadTypedGlobals(env, session, types); err != nil {
		_ = session.Close()

		return nil, fmt.Errorf("repl: preload globals: %w", err)
	}

	console.session = session

	return console, nil
}

// Eval evaluates one line, with the same contract as the package
// Eval function.
func (c *Console) Eval(line string) (output string, incomplete bool, err error) {
	return eval(c.env, c.session, c.mode, line)
}

// EvalTo evaluates one line like Eval, writing normal Lua print/expression
// output to out instead of returning it as a string. It is the adapter seam for
// hosts that want to merge print output with other writers (for example the
// hex/log handler) into one stream. incomplete is true for syntactically
// unfinished input; err is nil in that case.
func (c *Console) EvalTo(line string, out io.Writer) (incomplete bool, err error) {
	if out == nil {
		return false, errors.New("repl: EvalTo requires a non-nil writer")
	}

	return evalTo(c.env, c.session, c.mode, line, out)
}

// Mode returns the console's evaluation mode.
func (c *Console) Mode() Mode { return c.mode }

// Close releases the Teal session, when one exists.
func (c *Console) Close() error {
	if c.session == nil {
		return nil
	}

	err := c.session.Close()
	c.session = nil

	return err
}

// eval is the shared body behind Eval and Console.Eval.
func eval(env *hexlua.Environment, session *teal.Session, mode Mode, line string) (string, bool, error) {
	var buf bytes.Buffer

	incomplete, err := evalTo(env, session, mode, line, &buf)
	if incomplete {
		return "", true, nil
	}

	return buf.String(), false, err
}

// evalTo is the shared body behind eval and Console.EvalTo.
func evalTo(env *hexlua.Environment, session *teal.Session, mode Mode, line string, out io.Writer) (bool, error) {
	prev := env.Stdout()
	env.SetStdout(out)
	defer env.SetStdout(prev)

	lang := mode.toLanguage()

	if evalErr := evalLine(env, out, line, lang, session); evalErr != nil {
		if isIncompleteError(evalErr, lang) {
			return true, nil
		}

		return false, hexlua.SummaryError(evalErr)
	}

	return false, nil
}

// Run executes the read-eval-print loop with the given options and
// blocks until the user exits (Ctrl+D, "exit", "quit", ".exit", or
// ".quit") or an unrecoverable I/O error occurs.
//
// Run does not close a caller-provided Env — that's the caller's
// responsibility, since the same env typically outlives many REPL
// sessions (or in the framework case, the whole app process).
//
// In interactive mode, extra program options are forwarded to
// tea.NewProgram (input, output, context, and so on), mirroring
// hex/repl.Run.
func Run(opts Options, programOpts ...tea.ProgramOption) error {
	env := opts.Env

	// Bare-env path: create and close a private environment.
	if env == nil {
		env = hexlua.New()
		defer func() { _ = env.Close() }()
	}

	if opts.AppName == "" {
		opts.AppName = "hex"
	}

	// For Teal: initialise a persistent Teal env so declarations on
	// one line remain visible on subsequent lines. Loaded whenever
	// Teal *might* be used in this session:
	//
	//   - Scripted (non-interactive) runs load it only when Mode is
	//     Teal, since scripted callers pick one language up front.
	//   - Interactive runs load it always, since users can switch
	//     to Teal mode via `:mode teal` at any time and expect the
	//     session to be ready.
	var tealSession *teal.Session

	isTeal := opts.Mode == ModeTeal
	needTeal := isTeal || opts.Interactive
	if needTeal {
		if err := teal.Load(env.L); err != nil {
			return fmt.Errorf("repl: load teal: %w", err)
		}

		session, err := teal.NewSession(env.L)
		if err != nil {
			return fmt.Errorf("repl: teal session: %w", err)
		}

		defer func() { _ = session.Close() }()

		// Propagate any type stubs registered on the environment
		// (via env.SetType, called by framework providers when they
		// install their Lua modules) so require("db"), require("cache"),
		// etc. typecheck in Teal source.
		types := env.Types()
		for name, source := range types {
			if err := session.AddTypeStub(name, source); err != nil {
				return fmt.Errorf("repl: register type %q: %w", name, err)
			}
		}

		// Pre-declare each registered module as a global on the
		// session's persistent env. This works around Teal's
		// chunk-local scope for locals: `local db = require("db")`
		// on one line vanishes before the next line. Global
		// declarations persist across chunks, so `db.query(...)` on
		// any subsequent line typechecks against the .d.tl stub and
		// runs against the PreloadModule'd runtime module.
		//
		// Deterministic order keeps error messages stable.
		if err := preloadTypedGlobals(env, session, types); err != nil {
			return fmt.Errorf("repl: preload globals: %w", err)
		}

		tealSession = session
	}

	bannerHeader := fmt.Sprintf("%s repl — %s mode. Ctrl+D or \"exit\" to quit.", opts.AppName, opts.Mode)

	bannerLines := []string{bannerHeader}

	if opts.Banner != "" {
		bannerLines = append(bannerLines, opts.Banner)
	}

	if isTeal {
		bannerLines = append(bannerLines,
			"note: framework modules (db, cache, config, disk, env, errors, events, i18n, log, policy, queue, search, site, ai) are typed globals.",
			"      Your own vars need `global x: T = v` to persist across lines (locals die with the chunk).",
			"      Pass `--mode lua` for looser Lua semantics.",
		)
	}

	prompt := opts.AppName + "(" + opts.Mode.Short() + ")> "

	if opts.Interactive {
		return runInteractive(env, tealSession, opts.Mode, opts.AppName, strings.Join(bannerLines, "\n"), programOpts...)
	}

	return runScripted(env, tealSession, opts, prompt, bannerLines)
}

// runScripted is the plain-text loop used for pipes, tests, and any
// non-TTY caller. Reads from opts.In, writes to opts.Out/ErrOut,
// no terminal features.
func runScripted(env *hexlua.Environment, session *teal.Session, opts Options, prompt string, bannerLines []string) error {
	lang := opts.Mode.toLanguage()

	for _, line := range bannerLines {
		_, _ = fmt.Fprintln(opts.Out, line)
	}

	scanner := bufio.NewScanner(opts.In)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for {
		_, _ = fmt.Fprint(opts.Out, prompt)

		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return err
			}

			_, _ = fmt.Fprintln(opts.Out)

			return nil
		}

		line := scanner.Text()

		if isExitDirective(line) {
			return nil
		}

		if strings.TrimSpace(line) == "" {
			continue
		}

		if err := evalLine(env, opts.Out, line, lang, session); err != nil {
			hexlog.Error("repl: lua evaluation failed", errorLogArgs(err)...)

			view := errorView(err)
			_, _ = fmt.Fprintln(opts.ErrOut, "error:", view.String())

			if lang == hexlua.Teal {
				hint := TealErrorHint(view.Message)
				if hint != "" {
					_, _ = fmt.Fprintln(opts.ErrOut, hint)
				}
			}
		}
	}
}

// runInteractive drives the REPL through hex/repl,
// a Bubble Tea component with arrow-key editing, history, styled
// output, and explicit mode switching via `:mode <teal|lua|fennel>`
// (aliases `tl` and `fnl`). Requires a TTY on stdin.
//
// Three modes are wired here:
//
//	"teal"   — default when the user launched with Teal (prompt
//	           color #3e8b9b, hex's teal-tinted cyan; alias "tl").
//	"lua"    — default when the user launched with --mode lua
//	           (prompt color #000080, Lua's classic navy).
//	"fennel" — default when the user launched with --mode fennel
//	           (prompt color #fef3d7; alias "fnl").
//
// The first mode is the configured/--mode default. Typed input is
// never intercepted; `:mode` is the only way to switch.
func runInteractive(env *hexlua.Environment, session *teal.Session, defaultMode Mode, appName, banner string, programOpts ...tea.ProgramOption) error {
	// Detect the terminal's color capability once. Used by the
	// evaluator closure to reapply the profile after every
	// SetOutput swap — charm.Logger.SetOutput rebuilds its
	// internal renderer from the new writer, which auto-detects
	// TTY and falls back to Ascii for non-TTY writers like the
	// strings.Builder we swap in. Reapplying SetColorProfile AFTER
	// SetOutput is the only way to keep colors.
	//
	// The interactive REPL is TTY-gated at entry, so we KNOW the
	// terminal supports color; if env detection reports Ascii
	// anyway (common under cobra/tea wrapping), upgrade to
	// ANSI256.
	profile := termenv.NewOutput(os.Stdout).EnvColorProfile()
	if profile == termenv.Ascii {
		profile = termenv.ANSI256
	}

	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(profile)
	defer lipgloss.SetColorProfile(prevProfile)

	// evaluator is a synchronous closure the TUI calls for each
	// submitted line. Print output from Lua is redirected into the
	// same buffer as expression-return values so Result.Output
	// contains everything the user typed produced — no output goes
	// to os.Stdout during a REPL evaluation, which would otherwise
	// clobber Bubble Tea's render.
	//
	// The mode argument comes from the TUI's current mode, so
	// runtime language selection follows the visible prompt.
	evaluator := repl.EvaluatorFunc(func(mode, line string) repl.Result {
		if isExitDirective(line) {
			return repl.Result{Exit: true}
		}

		var outBuf strings.Builder

		// Redirect Lua's print AND hex/log's charm handler into the
		// same buffer so both flow through Result.Output into the REPL
		// transcript. Otherwise print() writes to os.Stdout and
		// log.info() writes to os.Stderr, both of which collide with
		// Bubble Tea's active render.
		origStdout := env.Stdout()
		env.SetStdout(&outBuf)
		defer env.SetStdout(origStdout)

		hexlog.SetOutput(&outBuf)
		hexlog.SetColorProfile(profile) // MUST come after SetOutput
		defer hexlog.SetOutput(os.Stderr)

		var lang hexlua.Language
		switch mode {
		case "teal":
			lang = hexlua.Teal
		case "fennel":
			lang = hexlua.Fennel
		default:
			lang = hexlua.Lua
		}

		// The Teal session only participates in Teal mode. Other
		// modes skip it and go through gopher-lua / Fennel directly.
		var sess *teal.Session
		if lang == hexlua.Teal {
			sess = session
		}

		if err := evalLine(env, &outBuf, line, lang, sess); err != nil {
			if isIncompleteError(err, lang) {
				return repl.Result{Incomplete: true}
			}

			// Restore the process log stream before reporting locally so the
			// traceback reaches logs instead of being captured into the UI
			// transcript as script output.
			hexlog.SetOutput(os.Stderr)
			hexlog.Error("repl: lua evaluation failed", errorLogArgs(err)...)

			view := errorView(err)
			errText := "error: " + view.String()

			if lang == hexlua.Teal {
				if hint := TealErrorHint(view.Message); hint != "" {
					errText += "\n" + hint
				}
			}

			return repl.Result{Output: strings.TrimRight(outBuf.String(), "\n"), Err: errText, Error: view}
		}

		return repl.Result{Output: strings.TrimRight(outBuf.String(), "\n")}
	})

	modes := Modes(appName, defaultMode)

	model := repl.New(repl.Options{
		Banner:       banner,
		Evaluator:    evaluator,
		Completer:    Completer(env),
		Modes:        modes,
		HistoryLimit: 1000,
		AppName:      appName,
	})

	// Load persisted history from disk. Failure is silent — first
	// run has no file, and a corrupt file isn't worth crashing the
	// REPL over.
	if hist := LoadHistory(appName); len(hist) > 0 {
		model = model.SetHistory(hist)
	}

	// Inline mode (no alt-screen): the compact component renders the
	// transcript/prompt/input view without hijacking the terminal's
	// scrollback.
	prog := tea.NewProgram(model, programOpts...)

	finalModel, err := prog.Run()

	// Persist whatever history the final model accumulated. Save on
	// error too — the user's typing shouldn't vanish because their
	// script threw. Failure to save is again silent (best-effort).
	if fm, ok := finalModel.(repl.Model); ok {
		_ = SaveHistory(appName, fm.History())
	}

	return err
}

// Modes returns the three REPL modes in default-first order: the first
// entry is what the user started with. Ordering the rest only affects display.
// It is exported so hex/repl/lua can reuse the same mode/prompt definitions.
func Modes(appName string, defaultMode Mode) []repl.Mode {
	tealMode := repl.Mode{
		Name:               "teal",
		Aliases:            []string{"tl"},
		Prompt:             appName + "(tl)> ",
		ContinuationPrompt: appName + "(tl). ",
		PromptColor:        lipgloss.Color("#3e8b9b"),
	}

	luaMode := repl.Mode{
		Name:               "lua",
		Prompt:             appName + "(lua)> ",
		ContinuationPrompt: appName + "(lua). ",
		PromptColor:        lipgloss.Color("#000080"),
	}

	// Fennel mode: Lisp-flavoured Lua compiler. Prompt in Fennel's
	// signature cream (#fef3d7).
	fennelMode := repl.Mode{
		Name:               "fennel",
		Aliases:            []string{"fnl"},
		Prompt:             appName + "(fnl)> ",
		ContinuationPrompt: appName + "(fnl). ",
		PromptColor:        lipgloss.Color("#fef3d7"),
	}

	// The FIRST mode in the slice is the default — what the user
	// started with. Ordering the rest doesn't matter for logic, only
	// display.
	var modes []repl.Mode
	switch defaultMode {
	case ModeLua:
		modes = []repl.Mode{luaMode, tealMode, fennelMode}
	case ModeFennel:
		modes = []repl.Mode{fennelMode, tealMode, luaMode}
	default:
		modes = []repl.Mode{tealMode, luaMode, fennelMode}
	}

	return modes
}

// historyPath returns the on-disk location of the REPL history file
// for appName. Uses os.UserConfigDir so it respects XDG on Linux
// (~/.config/<appName>/repl-history), Library/Application Support
// on macOS, and %AppData% on Windows.
func historyPath(appName string) (string, error) {
	if appName == "" {
		return "", fmt.Errorf("repl: empty appName")
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, appName, "repl-history"), nil
}

// LoadHistory reads the persisted history file for appName. Returns
// nil on any error — first run, missing file, permission denied, or
// corrupt content all fall through silently.
//
// Run uses it to seed the interactive session, and hosts that drive
// the REPL themselves (a Console behind their own TUI, say) can call
// it to restore the same <appName> history the CLI writes. The
// location follows os.UserConfigDir: $XDG_CONFIG_HOME/<appName>/
// repl-history on Linux, Library/Application Support on macOS,
// %AppData% on Windows.
func LoadHistory(appName string) []string {
	path, err := historyPath(appName)
	if err != nil {
		return nil
	}

	b, err := os.ReadFile(path) //nolint:gosec // G304: historyPath is os.UserConfigDir/<app>/repl-history
	if err != nil {
		return nil
	}

	trimmed := strings.TrimRight(string(b), "\n")
	if trimmed == "" {
		return nil
	}

	return strings.Split(trimmed, "\n")
}

// SaveHistory writes history to disk atomically: temp file then
// rename, so a crash mid-write doesn't leave a truncated history
// file. It creates missing parent directories. Best-effort — all
// errors are returned but Run ignores them (history persistence
// isn't critical).
//
// The counterpart to LoadHistory for hosts embedding the REPL; the
// on-disk format is one command per line, so multi-line entries
// round-trip as separate items.
func SaveHistory(appName string, history []string) error {
	path, err := historyPath(appName)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	tmp := path + ".tmp"

	if err := os.WriteFile(tmp, []byte(strings.Join(history, "\n")+"\n"), 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, path)
}

// TealErrorHint maps a Teal error message to a friendly one-line hint,
// or the empty string when nothing useful applies. Keeps the REPL's
// error output focused: one hint at most, targeted at the specific
// stumble. Exported so the hex/repl/lua adapter surfaces the same hint.
func TealErrorHint(msg string) string {
	switch {
	case strings.Contains(msg, "unknown variable"):
		return "hint: prefix with `global` to declare, e.g. `global foo: number = 12`"
	case strings.Contains(msg, "no type information for required module"):
		return "hint: Go-registered modules need a .d.tl type stub for Teal typechecking. Pass `--mode lua` to use them now."
	default:
		return ""
	}
}

// preloadTypedGlobals emits `global <name> = require("<name>")` for
// each registered module, evaluated inside the Teal session so both
// the compile-time type table and the runtime _G[name] are
// populated. Callers can then use each module by bare name (db,
// cache, log, ...) without a require() dance.
func preloadTypedGlobals(env *hexlua.Environment, session *teal.Session, types map[string]string) error {
	// Stable ordering by name so any error surfaces the same module
	// first every run.
	names := make([]string, 0, len(types))
	for name := range types {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		src := fmt.Sprintf("global %s = require(%q)", name, name)

		luaSrc, err := session.Compile(src, "<hex:preload>")
		if err != nil {
			return fmt.Errorf("compile %q: %w", name, err)
		}

		script, err := hexlua.Compile(luaSrc, "<hex:preload>")
		if err != nil {
			return fmt.Errorf("assemble %q: %w", name, err)
		}

		if err := env.Exec(script); err != nil {
			return fmt.Errorf("exec %q: %w", name, err)
		}
	}

	return nil
}

// isIncompleteError reports whether err from evalLine indicates the
// user's input is syntactically incomplete rather than genuinely
// wrong. When true the interactive REPL keeps the input buffered
// and shows a continuation prompt on the next line.
//
// Detection heuristics:
//
//	gopher-lua — "at EOF:" appears in the error when the parser
//	              hit end-of-input while expecting more. Real
//	              errors report a specific line:column.
//
//	Teal        — messages like "expected 'end' to close construct",
//	              "expected '}'", "expected ')'", "expected ']'"
//	              indicate an unclosed block/literal.
//
//	Fennel      — balanced-paren language, so the error message is
//	              typically "unexpected end of source" or contains
//	              "expected closing" / "unfinished". Since Fennel
//	              is Lisp-y, we're checking for open-paren/bracket
//	              mismatch phrasing.
func isIncompleteError(err error, lang hexlua.Language) bool {
	if err == nil {
		return false
	}

	msg := err.Error()

	switch lang {
	case hexlua.Teal:
		switch {
		case strings.Contains(msg, "to close construct"),
			strings.Contains(msg, "expected '}'"),
			strings.Contains(msg, "expected ')'"),
			strings.Contains(msg, "expected ']'"):
			return true
		}

		return false

	case hexlua.Fennel:
		switch {
		case strings.Contains(msg, "unexpected end of source"),
			strings.Contains(msg, "expected closing"),
			strings.Contains(msg, "unfinished"),
			strings.Contains(msg, "unclosed"):
			return true
		}

		return false

	default:
		return strings.Contains(msg, "at EOF:")
	}
}

// isExitDirective recognises the shell-conventional "exit" / "quit"
// commands and their Lua-style ".exit" cousin (matches Lua 5.4's
// interactive interpreter).
func isExitDirective(line string) bool {
	switch strings.TrimSpace(line) {
	case "exit", "quit", ".exit", ".quit":
		return true
	default:
		return false
	}
}

// evalLine dispatches evaluation based on language.
//
//	Lua / Teal — try expression form first (wrap in `return (...)`),
//	             fall back to statement. Uses Teal session for
//	             Teal mode when non-nil.
//	Fennel    — compile straight through the Fennel compiler; the
//	             compiler already emits `return ...` for top-level
//	             expressions, so no wrap dance is needed.
func evalLine(env *hexlua.Environment, out io.Writer, line string, lang hexlua.Language, tealSession *teal.Session) error {
	if lang == hexlua.Fennel {
		script, err := env.LoadString(line, "<repl>", hexlua.Fennel)
		if err != nil {
			return err
		}

		return execAndPrint(env, out, script)
	}

	// Lua / Teal: expression-wrap trick.
	wrapped := "return (" + line + ")"

	if script, err := loadReplChunk(env, tealSession, wrapped, lang); err == nil {
		return execAndPrint(env, out, script)
	}

	script, err := loadReplChunk(env, tealSession, line, lang)
	if err != nil {
		return err
	}

	return env.Exec(script)
}

// loadReplChunk compiles a Lua/Teal REPL line. Teal source with a
// live session uses the persistent env so prior declarations stay
// in scope. Not used for Fennel (Fennel dispatch is handled directly
// in evalLine).
func loadReplChunk(env *hexlua.Environment, session *teal.Session, source string, lang hexlua.Language) (*hexlua.Script, error) {
	if lang != hexlua.Teal {
		return env.LoadString(source, "<repl>", hexlua.Lua)
	}

	if session == nil {
		return env.LoadString(source, "<repl>", hexlua.Teal)
	}

	luaSrc, err := session.Compile(source, "<repl>")
	if err != nil {
		return nil, err
	}

	return hexlua.Compile(luaSrc, "<repl>")
}

// execAndPrint runs the compiled expression and prints its result if
// non-nil. Mirrors Lua's standard REPL behavior.
func execAndPrint(env *hexlua.Environment, out io.Writer, script *hexlua.Script) error {
	// The expression path expects one or more return values on top
	// of the stack after the call.
	before := env.L.GetTop()

	if err := env.Exec(script); err != nil {
		return err
	}

	after := env.L.GetTop()

	// Some Lua chunks return zero values, some many. Print each in
	// order, one per line. Skip anything that's nil to avoid noise
	// from `return nil` expressions.
	for i := before + 1; i <= after; i++ {
		v := env.L.Get(i)
		if v == lua.LNil {
			continue
		}

		_, _ = fmt.Fprintln(out, formatValue(v))
	}

	env.L.SetTop(before)

	return nil
}

// formatValue renders a Lua value for display in the REPL.
//
//   - strings render unquoted (Ruby-style)
//   - tables render as a bordered grid via tabulate() — array-of-
//     records becomes a real table with all keys as columns; other
//     shapes fall back to key/value or single-column layouts
//   - everything else uses gopher-lua's default String() rendering
//
// The table path replaces gopher-lua's default "table: 0x…" pointer
// output, which is useless for interactive inspection of query
// results.
func formatValue(v lua.LValue) string {
	if v == nil {
		return "nil"
	}

	if s, ok := v.(lua.LString); ok {
		return string(s)
	}

	if t, ok := v.(*lua.LTable); ok {
		return tabulate(t)
	}

	return v.String()
}
