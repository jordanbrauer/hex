// Package repl provides hex's embeddable Bubble Tea REPL component and
// standalone runner (ADR-0034). The component renders a compact
// transcript/prompt/input view by default and can toggle to a full-screen
// layout/HUD backed by the hex/tui/markup slot DSL. It depends only on
// evaluator/command/HUD/hook seams and hex/tui/markup — language runtimes,
// model catalogues, and app providers belong in adapter/provider packages.
//
// Embed the component directly:
//
//	m := repl.New(repl.Options{
//	    Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
//	        return repl.Result{Output: "hi"}
//	    }),
//	})
//
// Or run the standalone surface:
//
//	if err := repl.Run(repl.Options{Evaluator: repl.EchoEvaluator()}); err != nil { ... }
//
// Canonical errors surface in the transcript as a compact view carrying
// code, kind, message, fields, and public attrs/details (ErrorView), while
// tracebacks and causes stay in local logs. Result, CommandResult, HookEvent,
// and Model.LastError expose the structured metadata without breaking the
// existing text Err/transcript contract; plain Go/string errors keep their
// legacy text-only rendering. Panicking commands, keymaps, hooks, and
// evaluators are recovered into canonical internal error views so the Bubble
// Tea update loop never crashes.
package repl

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jordanbrauer/hex/tui/markup"
)

// maxTranscriptEntries caps the in-memory transcript so long sessions do not
// grow without bound.
const maxTranscriptEntries = 2000

// Result is what the evaluator returns for one submitted line.
type Result struct {
	// Output is normal (stdout-like) content, rendered in the default style.
	Output string

	// Err is error-like content, rendered in the error style.
	Err string

	// Error carries structured canonical error metadata for the result, when
	// available. Err remains the rendered transcript text for compatibility.
	Error *ErrorView

	// Exit requests the REPL loop to terminate cleanly.
	Exit bool

	// Incomplete signals that the submitted input is syntactically incomplete
	// (for example an unclosed block or table literal). The REPL buffers the
	// next line onto the current one instead of evaluating.
	Incomplete bool
}

// Evaluator evaluates one submitted line in the active mode. Implementations
// wrap a language runtime without introducing runtime dependencies into the
// REPL core.
type Evaluator interface {
	// Evaluate runs line in mode and returns its output, errors, and control
	// flags.
	Evaluate(mode, line string) Result
}

// EvaluatorFunc adapts a function to the Evaluator interface.
type EvaluatorFunc func(mode, line string) Result

// Evaluate calls f and is safe on a nil EvaluatorFunc.
func (f EvaluatorFunc) Evaluate(mode, line string) Result {
	if f == nil {
		return Result{}
	}

	return f(mode, line)
}

// Resetter is an optional interface an Evaluator may implement so :reset can
// clear language-session state (for example a persistent Teal session).
type Resetter interface {
	// Reset clears evaluator-owned session state.
	Reset() error
}

// Candidate is a single tab-completion suggestion.
type Candidate struct {
	// Text is the replacement text inserted from the completion prefix.
	Text string

	// Display is an optional label shown in a completion popup.
	Display string

	// Kind is an optional semantic tag ("function", "command", "mode", ...).
	Kind string
}

// Completer produces tab-completion candidates for the given input.
//
//	input      the full current input line
//	cursorPos  the byte position of the cursor within input
//
// Returns the candidates and the byte offset at which the current prefix
// begins. Empty candidates means no completion is available.
type Completer func(mode, input string, cursorPos int) (candidates []Candidate, prefixStart int)

// Mode describes a REPL mode — a language or command surface the user can
// switch to with the :mode command. Typed input is never intercepted to switch
// modes.
type Mode struct {
	// Name is passed to the Evaluator. Required and unique within
	// Options.Modes.
	Name string

	// Aliases are alternate names accepted by the :mode command and offered
	// in its argument completion (for example "tl" for "teal").
	Aliases []string

	// Prompt is rendered before the input line while this mode is active.
	Prompt string

	// ContinuationPrompt is rendered when the previous submission returned
	// Result.Incomplete. When empty, Prompt is used.
	ContinuationPrompt string

	// PromptColor, when non-nil, overrides the base Styles.Prompt foreground.
	PromptColor lipgloss.TerminalColor
}

// ViewMode selects the component's rendering mode.
type ViewMode int

const (
	// ViewCompact renders the transcript, prompt, and input only.
	ViewCompact ViewMode = iota
	// ViewFull renders the configured markup layout with HUD and key hints.
	ViewFull
)

// Options configures a new Model.
type Options struct {
	// Prompt is shown before the input line when Modes is empty. Defaults to
	// "> ".
	Prompt string

	// ContinuationPrompt is used in single-mode configurations when the
	// previous submission returned Result.Incomplete. Defaults to Prompt.
	ContinuationPrompt string

	// Completer, when non-nil, is called on Tab to compute evaluator
	// completions. Colon-command completion is handled before this.
	Completer Completer

	// Banner is optional text appended to the transcript on startup.
	Banner string

	// Evaluator is called for each submitted line. A nil evaluator reports an
	// error instead of panicking.
	Evaluator Evaluator

	// Modes are switchable language/mode entries. The first is the default.
	// Empty means a single-mode REPL.
	Modes []Mode

	// HistoryLimit caps the in-memory command history. Zero or negative means
	// unlimited.
	HistoryLimit int

	// AppName is the application name displayed by the HUD and :env.
	AppName string

	// Env is the environment label displayed by the HUD and :env.
	Env string

	// Catalog optionally supplies cached model/action counts for the HUD and
	// :env without importing hex/model. Catalogs that also implement
	// ModelCatalog supply model/action metadata for the browser panel.
	Catalog Catalog

	// Browser optionally supplies provider-contributed model/action metadata
	// for the browser panel. Nil creates an empty registry accessible through
	// Model.Browser.
	Browser *BrowserRegistry

	// Layout overrides the embedded full-view markup layout. Nil uses
	// DefaultLayout.
	Layout *markup.Layout

	// ViewMode selects the initial view. The zero value is compact.
	ViewMode ViewMode

	// AltScreen, when true, emits Bubble Tea alternate-screen commands when
	// toggling between compact and full views. Embedded hosts normally leave
	// this false.
	AltScreen bool

	// Width and Height are optional initial viewport dimensions. WindowSizeMsg
	// updates them at runtime.
	Width  int
	Height int

	// CommandRegistry, when non-nil, is used as the component's colon command
	// registry. Missing built-in commands are added automatically. Callers can
	// pre-populate the registry (or share it with an adapter) after adding
	// built-ins.
	CommandRegistry *CommandRegistry

	// Commands registers additional colon commands after the built-ins.
	Commands []Command

	// HUD, when non-nil, is used as the component's HUD registry. Missing
	// built-in segments are added automatically.
	HUD *HUDRegistry

	// Hooks, when non-nil, is used as the component's lifecycle hook registry.
	Hooks *HookRegistry

	// Keymaps, when non-nil, is used as the component's global keybinding
	// registry.
	Keymaps *KeymapRegistry
}

// Styles groups the lipgloss styles the component uses.
type Styles struct {
	Prompt             lipgloss.Style
	Input              lipgloss.Style
	Output             lipgloss.Style
	Error              lipgloss.Style
	Banner             lipgloss.Style
	Completion         lipgloss.Style
	CompletionSelected lipgloss.Style
	CompletionKind     lipgloss.Style
}

// DefaultStyles returns hex's default palette, tuned for readability against
// both light and dark terminals via AdaptiveColor.
func DefaultStyles() Styles {
	return Styles{
		Prompt: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#3e8b9b")).
			Bold(true),
		Input: lipgloss.NewStyle(),
		Output: lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#333333", Dark: "#DDDDDD"}),
		Error: lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#B00020", Dark: "#FF6B6B"}),
		Banner: lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#666666", Dark: "#888888"}),
		Completion: lipgloss.NewStyle(),
		CompletionSelected: lipgloss.NewStyle().
			Bold(true).
			Reverse(true),
		CompletionKind: lipgloss.NewStyle().Faint(true),
	}
}

// Model is the Bubble Tea model for the REPL component.
type Model struct {
	input      textinput.Model
	history    []string
	historyIdx int // -1 = editing a fresh line; else index into history
	liveInput  string
	banner     string
	started    bool
	shutdown   bool
	evaluate   Evaluator
	limit      int

	// Mode state.
	modes             []Mode
	modeIdx           int
	singleMode        bool
	fixedPrompt       string
	fixedContinuation string

	// Continuation state buffers lines whose join was not yet complete.
	inContinuation     bool
	continuationBuffer []string

	// Reverse incremental history search state.
	search historySearch

	// Completion state populated on Tab and walked on repeated Tabs.
	completer         Completer
	completionActive  bool
	completionCands   []Candidate
	completionIdx     int
	completionStart   int
	completionCurrent string

	// Full-view IDE-style completion popup state.
	completionMenu completionMenu

	// transcript holds styled rendered entries (banner, echoes, output,
	// errors, command output); submissions tracks evaluated lines.
	transcript  []string
	submissions []string
	lastError   *ErrorView
	styles      Styles

	// View/session metadata and registries.
	viewMode  ViewMode
	layout    *markup.Layout
	altScreen bool
	width     int
	height    int
	appName   string
	env       string
	catalog   Catalog
	browser   *BrowserRegistry
	commands  *CommandRegistry
	hud       *HUDRegistry
	hooks     *HookRegistry
	keymaps   *KeymapRegistry
	focused   bool

	// Browser panel state. The panel is hidden by default and toggled in the
	// full markup layout; compact mode never renders it.
	panelOpen       bool
	panelCursor     int
	collapsedModels map[string]bool
}

// New builds a Model.
func New(opts Options) Model {
	ti := textinput.New()
	ti.Prompt = "" // prompt is rendered in View for consistent styling
	ti.Focus()
	ti.CharLimit = 0

	m := Model{
		input:      ti,
		historyIdx: -1,
		banner:     opts.Banner,
		evaluate:   opts.Evaluator,
		limit:      opts.HistoryLimit,
		styles:     DefaultStyles(),
		modes:      append([]Mode(nil), opts.Modes...),
		singleMode: len(opts.Modes) == 0,
		completer:  opts.Completer,
		viewMode:   opts.ViewMode,
		layout:     opts.Layout,
		altScreen:  opts.AltScreen,
		width:      opts.Width,
		height:     opts.Height,
		appName:    opts.AppName,
		env:        opts.Env,
		catalog:    opts.Catalog,
		focused:    true,
	}

	if m.viewMode != ViewFull {
		m.viewMode = ViewCompact
	}

	if m.layout == nil {
		m.layout = DefaultLayout()
	}

	if m.appName == "" {
		m.appName = "hex"
	}

	if m.evaluate == nil {
		m.evaluate = EvaluatorFunc(func(_, _ string) Result {
			return Result{Err: "repl: no evaluator configured"}
		})
	}

	if m.singleMode {
		m.fixedPrompt = opts.Prompt
		if m.fixedPrompt == "" {
			m.fixedPrompt = "> "
		}

		m.fixedContinuation = opts.ContinuationPrompt
		if m.fixedContinuation == "" {
			m.fixedContinuation = m.fixedPrompt
		}
	}

	m.commands = opts.CommandRegistry
	if m.commands == nil {
		m.commands = NewCommandRegistry()
	}

	registerBuiltinCommands(m.commands)

	for _, cmd := range opts.Commands {
		if err := m.commands.Register(cmd); err != nil {
			m.appendError("repl: register command: " + err.Error())
		}
	}

	m.hud = opts.HUD
	if m.hud == nil {
		m.hud = NewHUDRegistry()
	}

	ensureDefaultHUDSegments(m.hud)

	m.browser = opts.Browser
	if m.browser == nil {
		m.browser = NewBrowserRegistry()
	}

	m.hooks = opts.Hooks
	if m.hooks == nil {
		m.hooks = NewHookRegistry()
	}

	m.keymaps = opts.Keymaps
	if m.keymaps == nil {
		m.keymaps = NewKeymapRegistry()
	}

	return m
}

// Init satisfies tea.Model. It starts the cursor blink when focused.
func (m Model) Init() tea.Cmd {
	if !m.focused {
		return nil
	}

	return textinput.Blink
}

// Update handles messages: key presses (submit, history navigation, completion,
// view toggle, exit), window-size updates, and forwards the rest to the
// textinput when focused.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.started {
		m.started = true

		if m.banner != "" {
			m.appendTranscript(m.styles.Banner.Render(m.banner))
		}

		m.appendHookErrors(m.hooks.Emit(EventStart, HookEvent{Mode: m.currentModeName()}))
		m.invalidateHUD()
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resetHistorySearch()
		m.resetCompletionMenu()

		return m, nil

	case tea.KeyMsg:
		if !m.focused {
			return m, nil
		}

		// Any key that isn't Tab / Shift+Tab breaks a compact completion cycle.
		if msg.Type != tea.KeyTab && msg.Type != tea.KeyShiftTab {
			m.resetCompletion()
		}

		if model, cmd, handled := m.handleKey(msg); handled {
			return model, cmd
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)

	if _, ok := msg.(tea.KeyMsg); ok && m.viewMode == ViewFull {
		m.recomputeCompletionMenu()
	}

	return m, cmd
}

// handleKey dispatches one focused key message through keymaps, history search,
// the browser panel, and the component's built-in controls. handled is false
// when the key should fall through to the text input.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	if handler, ok := m.keymaps.Lookup(keyNameForMsg(msg)); ok {
		m.resetCompletionMenu()

		result := invokeKeymap(handler, m.commandContext())
		if m.applyCommandResult(result) {
			return m, tea.Quit, true
		}

		return m, nil, true
	}

	if m.search.active {
		m.resetCompletionMenu()
		model, cmd := m.handleHistorySearchKey(msg)

		return model, cmd, true
	}

	if m.viewMode == ViewFull && m.panelOpen && m.handlePanelKey(msg) {
		return m, nil, true
	}

	return m.handleControlKey(msg)
}

// handlePanelKey applies full-view browser panel navigation keys and reports
// whether msg was consumed by the panel.
func (m *Model) handlePanelKey(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyUp:
		m.moveBrowserCursor(-1)
	case tea.KeyDown:
		m.moveBrowserCursor(1)
	case tea.KeyLeft:
		m.setSelectedModelExpanded(false)
	case tea.KeyRight:
		m.setSelectedModelExpanded(true)
	case tea.KeyEsc:
		m.closeBrowserPanel()
	default:
		return false
	}

	return true
}

// handleControlKey handles view, search, submission, continuation, and exit
// control keys before delegating history and completion navigation.
func (m Model) handleControlKey(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	switch msg.Type {
	case tea.KeyCtrlR:
		m.resetCompletionMenu()
		m.beginHistorySearch()

		return m, nil, true

	case tea.KeyCtrlO:
		m.resetCompletionMenu()
		model, cmd := m.toggleView()

		return model, cmd, true

	case tea.KeyCtrlB:
		m.resetCompletionMenu()

		if m.viewMode == ViewFull {
			m.toggleBrowserPanel()
		}

		return m, nil, true

	case tea.KeyCtrlC:
		// Ctrl+C in continuation mode aborts the pending buffer; outside
		// continuation it quits.
		if m.inContinuation {
			m.inContinuation = false
			m.continuationBuffer = nil
			m.input.SetValue("")
			m.resetCompletionMenu()

			return m, nil, true
		}

		m.emitShutdown()

		return m, tea.Quit, true

	case tea.KeyCtrlD:
		m.emitShutdown()

		return m, tea.Quit, true

	case tea.KeyEnter:
		if m.viewMode == ViewFull && m.panelOpen {
			m.toggleSelectedModel()

			return m, nil, true
		}

		if m.viewMode == ViewFull && m.completionMenu.active {
			m.acceptCompletionMenu()

			return m, nil, true
		}

		model, cmd := m.handleEnter()

		return model, cmd, true
	}

	return m.handleCompletionKey(msg)
}

// handleCompletionKey handles history/completion navigation keys. handled is
// false when the key is not a component control and should reach the text
// input.
func (m Model) handleCompletionKey(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	switch msg.Type {
	case tea.KeyUp:
		if m.viewMode == ViewFull && m.completionMenu.active {
			m.cycleCompletionMenu(-1)

			return m, nil, true
		}

		m.resetCompletionMenu()
		m.navigateHistory(-1)

		return m, nil, true

	case tea.KeyDown:
		if m.viewMode == ViewFull && m.completionMenu.active {
			m.cycleCompletionMenu(1)

			return m, nil, true
		}

		m.resetCompletionMenu()
		m.navigateHistory(1)

		return m, nil, true

	case tea.KeyTab:
		if m.viewMode == ViewFull {
			m.handleCompletionTab(1)

			return m, nil, true
		}

		if m.completionActive {
			m.cycleCompletion(1)

			return m, nil, true
		}

		m.beginCompletion()

		return m, nil, true

	case tea.KeyShiftTab:
		if m.viewMode == ViewFull {
			m.handleCompletionTab(-1)

			return m, nil, true
		}

		if !m.completionActive {
			return m, nil, false
		}

		m.cycleCompletion(-1)

		return m, nil, true

	case tea.KeyEsc:
		if m.viewMode == ViewFull {
			m.resetCompletionMenu()

			return m, nil, true
		}
	}

	return m, nil, false
}

// handleEnter submits the current input as a colon command or evaluator line.
func (m Model) handleEnter() (tea.Model, tea.Cmd) {
	m.resetHistorySearch()
	m.resetCompletionMenu()

	line := m.input.Value()
	m.input.SetValue("")
	m.historyIdx = -1
	m.liveInput = ""

	echo := m.renderPrompt() + m.styles.Input.Render(line)
	m.appendTranscript(echo)

	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, ":") {
		m.continuationBuffer = nil
		m.inContinuation = false

		if m.executeCommand(trimmed) {
			return m, tea.Quit
		}

		return m, nil
	}

	// Empty submits: in continuation mode, evaluate whatever is buffered.
	if trimmed == "" && !m.inContinuation {
		return m, nil
	}

	m.continuationBuffer = append(m.continuationBuffer, line)
	full := strings.Join(m.continuationBuffer, "\n")

	mode := m.currentModeName()
	result := evaluateLine(m.evaluate, mode, full)

	if result.Incomplete {
		m.inContinuation = true

		return m, nil
	}

	m.pushHistory(full)
	m.submissions = append(m.submissions, full)
	m.continuationBuffer = nil
	m.inContinuation = false

	if result.Output != "" {
		m.appendOutput(result.Output)
	}

	m.appendResultError(result.Err, result.Error)

	var hookErr error
	if result.Error != nil {
		hookErr = errors.New(result.Error.String())
	} else if result.Err != "" {
		hookErr = errors.New(result.Err)
	}

	m.appendHookErrors(m.hooks.Emit(EventSubmit, HookEvent{
		Input: full,
		Mode:  mode,
		Err:   hookErr,
		Error: result.Error,
	}))
	m.invalidateHUD()

	if result.Exit {
		m.emitShutdown()

		return m, tea.Quit
	}

	return m, nil
}

// toggleView switches between compact and full views.
func (m Model) toggleView() (tea.Model, tea.Cmd) {
	m.resetCompletionMenu()

	if m.viewMode == ViewFull {
		m.viewMode = ViewCompact
		m.panelOpen = false

		if m.altScreen {
			return m, tea.Cmd(tea.ExitAltScreen)
		}

		return m, nil
	}

	m.viewMode = ViewFull

	if m.altScreen {
		return m, tea.Cmd(tea.EnterAltScreen)
	}

	return m, nil
}

// executeCommand runs a colon command line and applies its effects. It reports
// whether the component should quit.
func (m *Model) executeCommand(line string) bool {
	return m.applyCommandResult(m.commands.Execute(m.commandContext(), line))
}

// applyCommandResult applies a command/keymap result to the component and
// reports whether the component should quit.
func (m *Model) applyCommandResult(result CommandResult) bool {
	if result.Mode != "" {
		if idx, ok := m.modeIndex(result.Mode); ok {
			m.setMode(idx)
		} else if result.Err == "" {
			result.Err = fmt.Sprintf("unknown mode %q", result.Mode)
		}
	}

	if result.Reset {
		if resetter, ok := m.evaluate.(Resetter); ok {
			if err := resetter.Reset(); err != nil && result.Err == "" {
				result.Err = err.Error()
			}
		}

		m.resetSession()
		m.appendHookErrors(m.hooks.Emit(EventReset, HookEvent{Mode: m.currentModeName()}))
		m.invalidateHUD()
	}

	if result.Output != "" {
		m.appendOutput(result.Output)
	}

	m.appendResultError(result.Err, result.Error)

	if result.Exit {
		m.emitShutdown()

		return true
	}

	return false
}

// View renders the compact transcript/prompt/input view or the full markup
// layout depending on ViewMode.
func (m Model) View() string {
	if m.viewMode == ViewFull {
		return m.renderFullView()
	}

	searchLine := m.renderHistorySearch()
	lines := m.transcriptLines()

	reserved := 1
	if searchLine != "" {
		reserved++
	}

	if m.height > 0 {
		lines = tailLines(lines, max(m.height-reserved, 0))
	}

	if searchLine != "" {
		lines = append(lines, searchLine)
	}

	lines = append(lines, m.renderPrompt()+m.input.View())

	return strings.Join(lines, "\n")
}

// renderFullView renders the configured markup layout with HUD, transcript,
// browser panel, input, and key hints.
func (m Model) renderFullView() string {
	panel := m.renderBrowserPanel()
	panelLines := 0
	if panel != "" {
		panelLines = len(strings.Split(panel, "\n"))
	}

	searchLine := m.renderHistorySearch()
	transcript := m.transcriptLines()

	reservedChrome := 3 + panelLines
	if searchLine != "" {
		reservedChrome++
	}

	if m.height > 0 {
		// Default chrome: header (1) + input (1) + footer (1), plus any
		// visible browser panel lines and the active search status line.
		transcript = tailLines(transcript, max(m.height-reservedChrome, 0))
	}

	if searchLine != "" {
		transcript = append(transcript, searchLine)
	}

	inputLine := m.renderPrompt() + m.input.View()
	combined := append(append([]string(nil), transcript...), inputLine)

	content := markup.LayoutContent{
		Components: map[string]string{
			"hud":        m.renderHUD(),
			"transcript": strings.Join(transcript, "\n"),
			"input":      inputLine,
			"browser":    panel,
			"panel":      panel,
			"repl":       strings.Join(combined, "\n"),
			"console":    strings.Join(combined, "\n"),
			"keyhints":   m.renderKeyhints(),
		},
		Slots: map[string]string{
			"completion": m.renderCompletionMenu(),
		},
	}

	layout := m.layout
	if layout == nil {
		layout = DefaultLayout()
	}

	return layout.Render(content, m.width, m.height)
}

// renderHUD renders the HUD registry for the current session metadata.
func (m Model) renderHUD() string {
	if m.hud == nil {
		return ""
	}

	return m.hud.Render(HUDContext{
		AppName: m.appName,
		Env:     m.env,
		Mode:    m.currentModeName(),
		Catalog: m.catalog,
		Width:   m.width,
	})
}

// renderPrompt returns the styled prompt for the active mode / continuation
// state.
func (m Model) renderPrompt() string {
	if m.singleMode {
		text := m.fixedPrompt
		if m.inContinuation {
			text = m.fixedContinuation
		}

		return m.styles.Prompt.Render(text)
	}

	mode := m.modes[m.modeIdx]

	style := m.styles.Prompt
	if mode.PromptColor != nil {
		style = style.Foreground(mode.PromptColor)
	}

	text := mode.Prompt
	if m.inContinuation && mode.ContinuationPrompt != "" {
		text = mode.ContinuationPrompt
	}

	return style.Render(text)
}

// currentModeName returns the active mode's Name, or "" for a single-mode
// REPL.
func (m Model) currentModeName() string {
	if m.singleMode || len(m.modes) == 0 {
		return ""
	}

	return m.modes[m.modeIdx].Name
}

// modeIndex resolves a mode name to its index.
func (m Model) modeIndex(name string) (int, bool) {
	for i, mode := range m.modes {
		if strings.EqualFold(mode.Name, name) {
			return i, true
		}
	}

	return 0, false
}

// setMode switches to idx and emits the mode.change lifecycle hook.
func (m *Model) setMode(idx int) {
	if idx == m.modeIdx || idx < 0 || idx >= len(m.modes) {
		return
	}

	m.modeIdx = idx
	m.resetCompletionMenu()
	m.appendHookErrors(m.hooks.Emit(EventModeChange, HookEvent{Mode: m.currentModeName()}))
	m.invalidateHUD()
}

// commandContext builds the command handler context from current session
// state.
func (m Model) commandContext() CommandContext {
	modes := make([]string, len(m.modes))
	aliases := make(map[string][]string, len(m.modes))

	for i, mode := range m.modes {
		modes[i] = mode.Name

		if len(mode.Aliases) > 0 {
			aliases[mode.Name] = append([]string(nil), mode.Aliases...)
		}
	}

	view := "compact"
	if m.viewMode == ViewFull {
		view = "full"
	}

	return CommandContext{
		AppName:     m.appName,
		Env:         m.env,
		Mode:        m.currentModeName(),
		Modes:       modes,
		ModeAliases: aliases,
		Catalog:     m.catalog,
		ViewMode:    view,
		PanelOpen:   m.panelOpen,
		Models:      mergedBrowserModels(m.catalog, m.browser),
		HUDSegments: m.hud.Segments(),
		KeymapKeys:  m.keymaps.Keys(),
		HookEvents:  m.hooks.EventCounts(),
	}
}

// emitShutdown emits the shutdown hook once.
func (m *Model) emitShutdown() {
	if m.shutdown {
		return
	}

	m.shutdown = true
	m.resetHistorySearch()
	m.resetCompletionMenu()
	m.appendHookErrors(m.hooks.Emit(EventShutdown, HookEvent{Mode: m.currentModeName()}))
}

// appendHookErrors surfaces hook callback errors in the transcript using
// compact canonical metadata when available.
func (m *Model) appendHookErrors(errs []error) {
	for _, err := range errs {
		if err == nil {
			continue
		}

		m.appendResultError(FormatError(err), ErrorViewOf(err))
	}
}

// appendResultError records structured error metadata and appends the rendered
// transcript line. When text is empty but view is set, the compact view is
// rendered.
func (m *Model) appendResultError(text string, view *ErrorView) {
	if view != nil {
		m.lastError = view
		if text == "" {
			text = view.String()
		}
	}

	if text != "" {
		m.appendError(text)
	}
}

// evaluateLine invokes the evaluator with a last-resort recover so a panicking
// evaluator cannot crash the Bubble Tea update loop.
func evaluateLine(evaluator Evaluator, mode, line string) (result Result) {
	defer func() {
		if recovered := recover(); recovered != nil {
			view := panicErrorView("repl: evaluator", recovered)
			result = Result{Err: "error: " + view.String(), Error: view}
		}
	}()

	return evaluator.Evaluate(mode, line)
}

// invokeKeymap invokes one keymap handler with a last-resort recover so a
// panicking keymap cannot crash the Bubble Tea update loop.
func invokeKeymap(handler KeymapHandler, ctx CommandContext) (result CommandResult) {
	defer func() {
		if recovered := recover(); recovered != nil {
			view := panicErrorView("repl: keymap", recovered)
			result = CommandResult{Err: view.String(), Error: view}
		}
	}()

	return handler(ctx)
}

// appendTranscript appends one rendered entry to the bounded transcript.
func (m *Model) appendTranscript(text string) {
	if text == "" {
		return
	}

	m.transcript = append(m.transcript, text)
	if len(m.transcript) > maxTranscriptEntries {
		m.transcript = m.transcript[len(m.transcript)-maxTranscriptEntries:]
	}
}

// appendOutput appends output styled as normal evaluator output.
func (m *Model) appendOutput(text string) {
	m.appendTranscript(m.styles.Output.Render(text))
}

// appendError appends error-styled text.
func (m *Model) appendError(text string) {
	m.appendTranscript(m.styles.Error.Render(text))
}

// transcriptLines flattens transcript entries into display lines.
func (m Model) transcriptLines() []string {
	var lines []string

	for _, entry := range m.transcript {
		lines = append(lines, strings.Split(entry, "\n")...)
	}

	return lines
}

// tailLines returns at most the last maxLines entries.
func tailLines(lines []string, maxLines int) []string {
	if maxLines < 0 {
		maxLines = 0
	}

	if len(lines) > maxLines {
		return lines[len(lines)-maxLines:]
	}

	if maxLines == 0 {
		return nil
	}

	return lines
}

// resetSession clears component-owned session and transcript state.
func (m *Model) resetSession() {
	m.transcript = nil
	m.submissions = nil
	m.lastError = nil
	m.history = nil
	m.historyIdx = -1
	m.liveInput = ""
	m.input.SetValue("")
	m.continuationBuffer = nil
	m.inContinuation = false
	m.panelOpen = false
	m.panelCursor = 0
	m.collapsedModels = nil
	m.resetCompletion()
	m.resetCompletionMenu()
	m.resetHistorySearch()
}

// Focus gives the component keyboard focus and starts the cursor blink.
func (m *Model) Focus() tea.Cmd {
	m.focused = true
	m.resetCompletionMenu()

	return m.input.Focus()
}

// Blur removes keyboard focus so the component ignores key messages and
// releases cursor blink. Any active history search is cleared.
func (m *Model) Blur() {
	m.focused = false
	m.input.Blur()
	m.resetCompletionMenu()
	m.resetHistorySearch()
}

// Focused reports whether the component currently accepts key input.
func (m Model) Focused() bool {
	return m.focused
}

// ViewMode reports the active compact/full view mode.
func (m Model) ViewMode() ViewMode {
	return m.viewMode
}

// SetViewMode returns the model with the requested view mode. Invalid values
// normalize to ViewCompact and close the full-view browser panel.
func (m Model) SetViewMode(mode ViewMode) Model {
	if mode != ViewFull {
		mode = ViewCompact
		m.panelOpen = false
	}

	m.viewMode = mode
	m.resetCompletionMenu()

	return m
}

// Size returns the current viewport dimensions in terminal cells.
func (m Model) Size() (width, height int) {
	return m.width, m.height
}

// CurrentMode returns the active mode's Name.
func (m Model) CurrentMode() string {
	return m.currentModeName()
}

// InContinuation reports whether the REPL is waiting for more input.
func (m Model) InContinuation() bool {
	return m.inContinuation
}

// Commands returns the component's colon command registry for runtime
// extension by hosts and providers.
func (m Model) Commands() *CommandRegistry {
	return m.commands
}

// HUD returns the component's HUD segment registry.
func (m Model) HUD() *HUDRegistry {
	return m.hud
}

// Browser returns the component's provider-contributed model/action metadata
// registry used by the browser panel.
func (m Model) Browser() *BrowserRegistry {
	return m.browser
}

// PanelOpen reports whether the hidden-by-default browser panel is currently
// open in full view.
func (m Model) PanelOpen() bool {
	return m.panelOpen
}

// Hooks returns the component's lifecycle hook registry.
func (m Model) Hooks() *HookRegistry {
	return m.hooks
}

// Keymaps returns the component's global keymap registry.
func (m Model) Keymaps() *KeymapRegistry {
	return m.keymaps
}

// RegisterKeymap binds a global key on the component's keymap registry.
func (m Model) RegisterKeymap(key string, handler KeymapHandler) error {
	if m.keymaps == nil {
		return errors.New("repl: model has no keymap registry")
	}

	return m.keymaps.Register(key, handler)
}

// RegisterCommand registers an extension colon command on the component's
// command registry.
func (m Model) RegisterCommand(cmd Command) error {
	if m.commands == nil {
		return errors.New("repl: model has no command registry")
	}

	return m.commands.Register(cmd)
}

// beginCompletion runs the command/evaluator completer against the current
// input + cursor and installs the first candidate.
func (m *Model) beginCompletion() {
	value := m.input.Value()
	cursor := m.input.Position()

	candidates, prefixStart := m.complete(value, cursor)
	if len(candidates) == 0 {
		return
	}

	m.completionActive = true
	m.completionCands = candidates
	m.completionIdx = 0
	m.completionStart = prefixStart
	m.completionCurrent = value[prefixStart:cursor]

	m.applyCandidate(candidates[0].Text)

	if len(candidates) == 1 {
		m.completionActive = false
		m.completionCands = nil
	}
}

// complete routes colon input to the command registry and everything else to
// the configured evaluator completer.
func (m *Model) complete(input string, cursor int) ([]Candidate, int) {
	candidates, start, _ := m.completeDetailed(input, cursor)

	return candidates, start
}

// completeDetailed is complete plus whether the colon-command registry handled
// the input instead of the evaluator completer.
func (m *Model) completeDetailed(input string, cursor int) ([]Candidate, int, bool) {
	if m.commands != nil {
		if cands, start, handled := m.commands.Complete(m.commandContext(), input, cursor); handled {
			return cands, start, true
		}
	}

	if m.completer == nil {
		return nil, 0, false
	}

	candidates, start := m.completer(m.currentModeName(), input, cursor)

	return candidates, start, false
}

// cycleCompletion advances or reverses through the active candidates.
func (m *Model) cycleCompletion(delta int) {
	if !m.completionActive || len(m.completionCands) == 0 {
		return
	}

	m.completionIdx = (m.completionIdx + delta + len(m.completionCands)) % len(m.completionCands)
	m.applyCandidate(m.completionCands[m.completionIdx].Text)
}

// applyCandidate replaces the completion range with cand and moves the cursor
// to the end of the inserted text.
func (m *Model) applyCandidate(cand string) {
	value := m.input.Value()
	prefix := value[:m.completionStart]
	suffix := value[m.completionStart+len(m.completionCurrent):]

	m.input.SetValue(prefix + cand + suffix)
	m.input.SetCursor(m.completionStart + len(cand))
	m.completionCurrent = cand
}

// resetCompletion abandons any active completion cycle.
func (m *Model) resetCompletion() {
	m.completionActive = false
	m.completionCands = nil
	m.completionIdx = 0
	m.completionStart = 0
	m.completionCurrent = ""
}

// pushHistory records line, trimming the oldest entry past HistoryLimit.
func (m *Model) pushHistory(line string) {
	m.history = append(m.history, line)

	if m.limit > 0 && len(m.history) > m.limit {
		m.history = m.history[len(m.history)-m.limit:]
	}
}

// navigateHistory moves through the history buffer.
func (m *Model) navigateHistory(delta int) {
	m.resetCompletionMenu()

	if len(m.history) == 0 {
		return
	}

	if m.historyIdx == -1 && delta < 0 {
		m.liveInput = m.input.Value()
		m.historyIdx = len(m.history) - 1
		m.input.SetValue(m.history[m.historyIdx])
		m.input.CursorEnd()

		return
	}

	next := m.historyIdx + delta

	if next < 0 {
		return
	}

	if next >= len(m.history) {
		m.historyIdx = -1
		m.input.SetValue(m.liveInput)
		m.input.CursorEnd()

		return
	}

	m.historyIdx = next
	m.input.SetValue(m.history[m.historyIdx])
	m.input.CursorEnd()
}

// Styles returns the current style set for read-only inspection.
func (m Model) Styles() Styles {
	return m.styles
}

// SetStyles replaces the style set and returns the modified model.
func (m Model) SetStyles(s Styles) Model {
	m.styles = s

	return m
}

// History returns a copy of the current in-memory command history.
func (m Model) History() []string {
	out := make([]string, len(m.history))
	copy(out, m.history)

	return out
}

// SetHistory replaces the in-memory history and returns the modified model.
func (m Model) SetHistory(h []string) Model {
	m.history = append([]string(nil), h...)
	m.historyIdx = -1
	m.resetCompletionMenu()
	m.resetHistorySearch()

	return m
}

// Submissions returns a copy of the lines submitted to the evaluator.
func (m Model) Submissions() []string {
	out := make([]string, len(m.submissions))
	copy(out, m.submissions)

	return out
}

// Echoes returns a copy of the rendered transcript entries in order.
func (m Model) Echoes() []string {
	out := make([]string, len(m.transcript))
	copy(out, m.transcript)

	return out
}

// LastError returns the structured metadata for the most recent evaluator,
// command, keymap, or hook failure, or nil when no failure has been recorded.
func (m Model) LastError() *ErrorView {
	if m.lastError == nil {
		return nil
	}

	copyView := *m.lastError

	return &copyView
}
