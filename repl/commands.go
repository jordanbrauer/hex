package repl

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// CommandContext carries the session state command handlers inspect. Handlers
// are pure: they describe requested effects through CommandResult and the
// component applies them.
type CommandContext struct {
	// AppName is the application name from Options.AppName.
	AppName string
	// Env is the environment label from Options.Env.
	Env string
	// Mode is the active mode name, or "" for a single-mode REPL.
	Mode string
	// Modes lists the configured mode names in display order.
	Modes []string
	// ModeAliases maps each mode name to its alternate names accepted by
	// :mode (for example "teal" -> ["tl"]).
	ModeAliases map[string][]string
	// Catalog is the optional model catalog metadata source.
	Catalog Catalog
	// ViewMode is the active view label: "compact" or "full".
	ViewMode string
	// PanelOpen reports whether the full-view model/action browser panel is open.
	PanelOpen bool
	// Models is a read-only snapshot of merged catalog and browser metadata.
	Models []ModelMetadata
	// HUDSegments is a read-only snapshot of HUD segments in render order.
	HUDSegments []HUDSegment
	// KeymapKeys is a read-only snapshot of registered keymap names in lexical
	// order.
	KeymapKeys []string
	// HookEvents is a read-only snapshot of lifecycle and custom hook subscriber
	// counts.
	HookEvents []HookEventCount
}

// CommandResult is what a colon command returns to the component.
type CommandResult struct {
	// Output is normal output appended to the transcript.
	Output string
	// Err is error output appended to the transcript.
	Err string
	// Error carries structured canonical error metadata when available. When
	// Err is empty, the component renders Error in the compact transcript form.
	Error *ErrorView
	// Exit requests a clean REPL exit.
	Exit bool
	// Reset requests the component clear its session state before showing
	// Output.
	Reset bool
	// Mode requests switching to the named mode.
	Mode string
}

// CommandHandler executes one colon command.
type CommandHandler func(ctx CommandContext, args []string) CommandResult

// CommandCompleter returns argument completions for a colon command. args are
// arguments already completed before prefix; prefix is the argument fragment
// at the cursor. Candidates replace prefix.
type CommandCompleter func(ctx CommandContext, args []string, prefix string) []Candidate

// Command describes one colon-prefixed REPL command.
type Command struct {
	// Name is the command name without the leading colon.
	Name string
	// Aliases are alternate names without the leading colon.
	Aliases []string
	// Description is the one-line help text shown by :help.
	Description string
	// Usage is the optional argument synopsis shown after the command name.
	Usage string
	// Handler executes the command and must not block the UI.
	Handler CommandHandler
	// Complete optionally supplies argument completions for the command.
	Complete CommandCompleter
}

// CommandRegistry is the flat colon-command registry used by the REPL. It
// owns built-in commands plus Go/Lua-registered extension commands and is safe
// for concurrent registration and execution. Built-in command names and
// aliases are reserved and cannot be registered by extensions.
type CommandRegistry struct {
	mu       sync.RWMutex
	commands []Command
	index    map[string]int
}

// NewCommandRegistry creates an empty command registry.
func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{index: map[string]int{}}
}

// normalizeCommandName trims whitespace and a leading colon and lowercases the
// name for case-insensitive lookup.
func normalizeCommandName(name string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), ":"))
}

// reservedCommandNames lists built-in command names and aliases that extension
// commands may not register.
var reservedCommandNames = map[string]bool{
	"help":    true,
	"mode":    true,
	"env":     true,
	"models":  true,
	"hud":     true,
	"keys":    true,
	"keymaps": true,
	"hooks":   true,
	"reset":   true,
	"quit":    true,
	"q":       true,
}

// Register adds an extension command and its aliases. Names must be non-empty,
// unique, not reserved by a built-in command, and have non-nil handlers.
func (r *CommandRegistry) Register(cmd Command) error {
	return r.register(cmd, false)
}

// registerBuiltin adds a built-in command, bypassing the extension reservation
// check while still enforcing uniqueness within the registry.
func (r *CommandRegistry) registerBuiltin(cmd Command) error {
	return r.register(cmd, true)
}

// register implements command and alias validation and insertion.
func (r *CommandRegistry) register(cmd Command, builtin bool) error {
	name := normalizeCommandName(cmd.Name)
	if name == "" {
		return errors.New("repl: command name cannot be empty")
	}

	if cmd.Handler == nil {
		return fmt.Errorf("repl: command %q has nil handler", name)
	}

	if !builtin && reservedCommandNames[name] {
		return fmt.Errorf("repl: command %q is reserved by a built-in command", name)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.index == nil {
		r.index = map[string]int{}
	}

	if _, exists := r.index[name]; exists {
		return fmt.Errorf("repl: duplicate command %q", name)
	}

	aliases := make([]string, 0, len(cmd.Aliases))
	seenAliases := map[string]bool{name: true}

	for _, raw := range cmd.Aliases {
		alias := normalizeCommandName(raw)
		if alias == "" {
			return fmt.Errorf("repl: command %q has an empty alias", name)
		}

		if seenAliases[alias] {
			return fmt.Errorf("repl: command %q has duplicate alias %q", name, alias)
		}

		if !builtin && reservedCommandNames[alias] {
			return fmt.Errorf("repl: command %q alias %q is reserved by a built-in command", name, alias)
		}

		if _, exists := r.index[alias]; exists {
			return fmt.Errorf("repl: command %q alias %q conflicts with an existing command", name, alias)
		}

		seenAliases[alias] = true
		aliases = append(aliases, alias)
	}

	cmd.Name = name
	cmd.Aliases = aliases

	idx := len(r.commands)
	r.commands = append(r.commands, cmd)
	r.index[name] = idx

	for _, alias := range aliases {
		r.index[alias] = idx
	}

	return nil
}

// Lookup resolves a command name or alias.
func (r *CommandRegistry) Lookup(name string) (Command, bool) {
	if r == nil {
		return Command{}, false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	idx, ok := r.index[normalizeCommandName(name)]
	if !ok {
		return Command{}, false
	}

	return r.commands[idx], true
}

// All returns a copy of the registered commands in registration order.
func (r *CommandRegistry) All() []Command {
	if r == nil {
		return nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Command, len(r.commands))
	copy(out, r.commands)

	return out
}

// Unregister removes the command named name (or any of its aliases) and
// reports whether a command was removed. It is the cleanup seam adapters use
// when a REPL hook scope shuts down.
func (r *CommandRegistry) Unregister(name string) bool {
	if r == nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	idx, ok := r.index[normalizeCommandName(name)]
	if !ok {
		return false
	}

	r.commands = append(r.commands[:idx], r.commands[idx+1:]...)
	r.index = map[string]int{}

	for i, cmd := range r.commands {
		r.index[cmd.Name] = i

		for _, alias := range cmd.Aliases {
			r.index[alias] = i
		}
	}

	return true
}

// Execute parses and runs a colon command line such as ":mode lua". Unknown
// commands produce an error result. A panicking command handler is recovered
// into a canonical internal error result rather than crashing the UI.
func (r *CommandRegistry) Execute(ctx CommandContext, line string) (result CommandResult) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return CommandResult{}
	}

	name := normalizeCommandName(fields[0])

	defer func() {
		if recovered := recover(); recovered != nil {
			view := panicErrorView("repl: command :"+name, recovered)
			result = CommandResult{Err: view.String(), Error: view}
		}
	}()

	cmd, ok := r.Lookup(name)
	if !ok {
		return CommandResult{Err: fmt.Sprintf("unknown command :%s (try :help)", name)}
	}

	return cmd.Handler(ctx, fields[1:])
}

// Complete produces colon-command name or argument candidates for input.
// handled reports whether input was a colon command context; when false the
// component should fall back to its evaluator completer.
func (r *CommandRegistry) Complete(ctx CommandContext, input string, cursorPos int) (candidates []Candidate, prefixStart int, handled bool) {
	if r == nil || !strings.HasPrefix(input, ":") {
		return nil, 0, false
	}

	if cursorPos > len(input) {
		cursorPos = len(input)
	}

	if cursorPos < 0 {
		cursorPos = 0
	}

	rest := input[:cursorPos]

	space := strings.IndexAny(rest, " \t")
	if space == -1 {
		prefix := rest[1:]

		for _, cmd := range r.All() {
			display := ":" + cmd.Name
			if cmd.Description != "" {
				display += " — " + cmd.Description
			}

			// Rank bare command names so exact and prefix matches are not
			// demoted by the leading colon; restore the colon afterwards.
			candidates = append(candidates, Candidate{
				Text:    cmd.Name,
				Display: display,
				Kind:    "command",
			})
		}

		ranked := RankCandidates(prefix, candidates, true)
		for i := range ranked {
			ranked[i].Text = ":" + ranked[i].Text
		}

		return ranked, 0, true
	}

	cmdName := rest[1:space]

	cmd, ok := r.Lookup(cmdName)
	if !ok || cmd.Complete == nil {
		return nil, 0, true
	}

	after := input[space+1 : cursorPos]
	prefixStartRel := strings.LastIndexAny(after, " \t") + 1
	prefix := after[prefixStartRel:]
	prefixStart = space + 1 + prefixStartRel

	var priorArgs []string
	if prior := strings.TrimSpace(after[:prefixStartRel]); prior != "" {
		priorArgs = strings.Fields(prior)
	}

	return cmd.Complete(ctx, priorArgs, prefix), prefixStart, true
}

// resolveModeName resolves a :mode argument against configured mode names and
// their aliases, returning the canonical mode name.
func resolveModeName(ctx CommandContext, name string) (string, bool) {
	wanted := normalizeCommandName(name)

	for _, mode := range ctx.Modes {
		if normalizeCommandName(mode) == wanted {
			return mode, true
		}
	}

	for _, mode := range ctx.Modes {
		for _, alias := range ctx.ModeAliases[mode] {
			if normalizeCommandName(alias) == wanted {
				return mode, true
			}
		}
	}

	return "", false
}

// registerBuiltinCommands registers the built-in colon command set.
//
//nolint:gocognit,funlen // flat built-in command registration block; each closure is an independent command.
func registerBuiltinCommands(r *CommandRegistry) {
	_ = r.registerBuiltin(Command{
		Name:        "help",
		Description: "Show available REPL commands",
		Usage:       "[command]",
		Handler: func(ctx CommandContext, args []string) CommandResult {
			if len(args) > 0 {
				cmd, ok := r.Lookup(args[0])
				if !ok {
					return CommandResult{Err: fmt.Sprintf("unknown command :%s", normalizeCommandName(args[0]))}
				}

				return CommandResult{Output: formatCommandHelp(cmd)}
			}

			commands := r.All()
			lines := make([]string, 0, len(commands))
			for _, cmd := range commands {
				lines = append(lines, formatCommandHelp(cmd))
			}

			return CommandResult{Output: strings.Join(lines, "\n")}
		},
	})
	_ = r.registerBuiltin(Command{
		Name:        "mode",
		Description: "Show or switch the active language mode",
		Usage:       "[name]",
		Handler: func(ctx CommandContext, args []string) CommandResult {
			current := ctx.Mode
			if current == "" {
				current = "default"
			}

			if len(args) == 0 {
				if len(ctx.Modes) == 0 {
					return CommandResult{Output: "mode: " + current}
				}

				return CommandResult{Output: fmt.Sprintf("mode: %s (available: %s)", current, strings.Join(ctx.Modes, ", "))}
			}

			if len(args) > 1 {
				return CommandResult{Err: "usage: :mode [name]"}
			}

			if mode, ok := resolveModeName(ctx, args[0]); ok {
				return CommandResult{Mode: mode, Output: "mode: " + mode}
			}

			if len(ctx.Modes) == 0 {
				return CommandResult{Err: fmt.Sprintf("unknown mode %q (no switchable modes configured)", args[0])}
			}

			return CommandResult{Err: fmt.Sprintf("unknown mode %q (available: %s)", args[0], strings.Join(ctx.Modes, ", "))}
		},
		Complete: func(ctx CommandContext, args []string, prefix string) []Candidate {
			if len(args) > 0 {
				return nil
			}

			var cands []Candidate
			seen := map[string]bool{}

			add := func(name string) {
				key := normalizeCommandName(name)
				if seen[key] {
					return
				}

				seen[key] = true
				cands = append(cands, Candidate{Text: name, Kind: "mode"})
			}

			for _, mode := range ctx.Modes {
				add(mode)

				for _, alias := range ctx.ModeAliases[mode] {
					add(alias)
				}
			}

			return RankCandidates(prefix, cands, true)
		},
	})
	_ = r.registerBuiltin(Command{
		Name:        "env",
		Description: "Show app, environment, mode, view, panel, and catalog metadata",
		Handler: func(ctx CommandContext, _ []string) CommandResult {
			lines := make([]string, 0, 7)
			if ctx.AppName != "" {
				lines = append(lines, "app: "+ctx.AppName)
			}

			if ctx.Env != "" {
				lines = append(lines, "env: "+ctx.Env)
			}

			mode := ctx.Mode
			if mode == "" {
				mode = "default"
			}

			view := ctx.ViewMode
			if view == "" {
				view = "compact"
			}

			panel := "closed"
			if ctx.PanelOpen {
				panel = "open"
			}

			lines = append(lines,
				"mode: "+mode,
				"view: "+view,
				"panel: "+panel,
			)

			if ctx.Catalog != nil {
				lines = append(lines,
					fmt.Sprintf("models: %d", ctx.Catalog.ModelCount()),
					fmt.Sprintf("actions: %d", ctx.Catalog.ActionCount()),
				)
			}

			return CommandResult{Output: strings.Join(lines, "\n")}
		},
	})
	registerIntrospectionCommands(r)
	_ = r.registerBuiltin(Command{
		Name:        "reset",
		Description: "Reset the REPL session state",
		Handler: func(_ CommandContext, _ []string) CommandResult {
			return CommandResult{Reset: true, Output: "reset: session state cleared"}
		},
	})
	_ = r.registerBuiltin(Command{
		Name:        "quit",
		Aliases:     []string{"q"},
		Description: "Quit the REPL",
		Handler: func(_ CommandContext, _ []string) CommandResult {
			return CommandResult{Exit: true}
		},
	})
}

// registerIntrospectionCommands registers the read-only inspection commands
// backed solely by CommandContext snapshots.
//
//nolint:funlen // flat built-in command registration block; each closure is an independent command.
func registerIntrospectionCommands(r *CommandRegistry) {
	_ = r.registerBuiltin(Command{
		Name:        "models",
		Description: "List cached model metadata and actions",
		Usage:       "[model]",
		Handler:     runModelsCommand,
		Complete:    completeModelsCommand,
	})
	_ = r.registerBuiltin(Command{
		Name:        "hud",
		Description: "List HUD segments with align, order, and update mode",
		Handler:     runHUDCommand,
	})
	_ = r.registerBuiltin(Command{
		Name:        "keys",
		Aliases:     []string{"keymaps"},
		Description: "List built-in controls and registered keymaps",
		Handler:     runKeysCommand,
	})
	_ = r.registerBuiltin(Command{
		Name:        "hooks",
		Description: "List hook events and subscriber counts",
		Handler:     runHooksCommand,
	})
}

// keyControl is one built-in interactive keybinding shown by :keys.
type keyControl struct {
	key         string
	description string
}

// builtinKeyControls lists the component's built-in controls in deterministic
// display order.
var builtinKeyControls = []keyControl{
	{key: "ctrl-o", description: "toggle compact and full-screen views"},
	{key: "ctrl-b", description: "toggle the model/action browser panel in full view"},
	{key: "ctrl-r", description: "search command history in reverse"},
	{key: "tab", description: "complete colon commands and arguments (or open the full-view completion popup)"},
	{key: "shift-tab", description: "cycle completions backward (or cycle the full-view completion popup backward)"},
	{key: "up", description: "walk command history (or cycle the completion popup / move browser selection when open)"},
	{key: "down", description: "walk command history (or cycle the completion popup / move browser selection when open)"},
	{key: "left", description: "collapse the selected browser model"},
	{key: "right", description: "expand the selected browser model"},
	{key: "enter", description: "submit input (or accept the completion popup suggestion / toggle the selected model when browser is open)"},
	{key: "esc", description: "dismiss the completion popup or close the browser panel"},
	{key: "ctrl-c", description: "abort continuation buffer, otherwise quit"},
	{key: "ctrl-d", description: "quit cleanly and emit shutdown"},
}

// runModelsCommand renders the model list or one model's cached actions.
func runModelsCommand(ctx CommandContext, args []string) CommandResult {
	if len(args) > 1 {
		return CommandResult{Err: "usage: :models [model]"}
	}

	if len(args) == 0 {
		if len(ctx.Models) == 0 {
			return CommandResult{Output: emptyModelsMessage(ctx.Catalog)}
		}

		lines := make([]string, 0, len(ctx.Models))
		for _, meta := range ctx.Models {
			lines = append(lines, fmt.Sprintf(
				"%s — table: %s  collection: %s  actions: %d",
				sanitizePanelText(meta.Name),
				dashIfEmpty(sanitizePanelText(meta.Table)),
				dashIfEmpty(sanitizePanelText(meta.Collection)),
				len(meta.Actions),
			))
		}

		return CommandResult{Output: strings.Join(lines, "\n")}
	}

	query := strings.TrimSpace(args[0])
	meta, ok := findModelMetadata(ctx.Models, query)
	if !ok {
		if len(ctx.Models) == 0 {
			return CommandResult{Err: fmt.Sprintf("unknown model %q (%s)", query, emptyModelsMessage(ctx.Catalog))}
		}

		names := make([]string, 0, len(ctx.Models))
		for _, item := range ctx.Models {
			names = append(names, item.Name)
		}

		return CommandResult{Err: fmt.Sprintf("unknown model %q (available: %s)", query, strings.Join(names, ", "))}
	}

	lines := []string{
		"model: " + sanitizePanelText(meta.Name),
		"table: " + dashIfEmpty(sanitizePanelText(meta.Table)),
		"collection: " + dashIfEmpty(sanitizePanelText(meta.Collection)),
		fmt.Sprintf("actions: %d", len(meta.Actions)),
	}

	if len(meta.Actions) == 0 {
		lines = append(lines, "  (no actions)")
	}

	for _, action := range meta.Actions {
		lines = append(lines, fmt.Sprintf(
			"  - %s  description: %s  kind: %s  transactional: %t",
			sanitizePanelText(action.Name),
			dashIfEmpty(sanitizePanelText(action.Description)),
			dashIfEmpty(sanitizePanelText(action.Kind)),
			action.Transactional,
		))
	}

	return CommandResult{Output: strings.Join(lines, "\n")}
}

// completeModelsCommand suggests model names for the :models argument using
// case-sensitive fuzzy matching.
func completeModelsCommand(ctx CommandContext, args []string, prefix string) []Candidate {
	if len(args) > 0 {
		return nil
	}

	var candidates []Candidate
	for _, meta := range ctx.Models {
		candidates = append(candidates, Candidate{Text: meta.Name, Display: meta.Name, Kind: "model"})
	}

	return RankCandidates(prefix, candidates, false)
}

// runHUDCommand lists registered HUD segment metadata without invoking render
// callbacks.
func runHUDCommand(ctx CommandContext, args []string) CommandResult {
	if len(args) > 0 {
		return CommandResult{Err: "usage: :hud"}
	}

	if len(ctx.HUDSegments) == 0 {
		return CommandResult{Output: "hud: no segments"}
	}

	segments := append([]HUDSegment(nil), ctx.HUDSegments...)
	sort.SliceStable(segments, func(i, j int) bool {
		if segments[i].Align != segments[j].Align {
			return segments[i].Align < segments[j].Align
		}

		return segments[i].Order < segments[j].Order
	})

	lines := make([]string, 0, len(segments)+1)
	lines = append(lines, fmt.Sprintf("hud: %d %s", len(segments), countNoun(len(segments), "segment", "segments")))

	for _, seg := range segments {
		lines = append(lines, fmt.Sprintf(
			"  %s  align: %s  order: %d  update: %s",
			sanitizePanelText(seg.Name),
			seg.Align.String(),
			seg.Order,
			seg.Update.String(),
		))
	}

	return CommandResult{Output: strings.Join(lines, "\n")}
}

// runKeysCommand lists built-in controls plus registered keymap keys.
func runKeysCommand(ctx CommandContext, args []string) CommandResult {
	if len(args) > 0 {
		return CommandResult{Err: "usage: :keys"}
	}

	lines := make([]string, 0, len(builtinKeyControls)+len(ctx.KeymapKeys)+2)
	lines = append(lines, "built-in controls:")

	for _, control := range builtinKeyControls {
		lines = append(lines, fmt.Sprintf("  %s — %s", control.key, control.description))
	}

	if len(ctx.KeymapKeys) == 0 {
		lines = append(lines, "registered keymaps: none")

		return CommandResult{Output: strings.Join(lines, "\n")}
	}

	keys := append([]string(nil), ctx.KeymapKeys...)
	sort.Strings(keys)
	lines = append(lines, fmt.Sprintf("registered keymaps: %d", len(keys)))

	for _, key := range keys {
		lines = append(lines, "  "+sanitizePanelText(key))
	}

	return CommandResult{Output: strings.Join(lines, "\n")}
}

// runHooksCommand lists lifecycle and custom hook events with subscriber
// counts.
func runHooksCommand(ctx CommandContext, args []string) CommandResult {
	if len(args) > 0 {
		return CommandResult{Err: "usage: :hooks"}
	}

	counts := normalizedHookEventCounts(ctx.HookEvents)
	lines := make([]string, 0, len(counts)+1)
	lines = append(lines, "hook events:")

	for _, item := range counts {
		lines = append(lines, fmt.Sprintf(
			"  %s: %d %s",
			item.Event,
			item.Subscribers,
			countNoun(item.Subscribers, "subscriber", "subscribers"),
		))
	}

	return CommandResult{Output: strings.Join(lines, "\n")}
}

// emptyModelsMessage describes why no model metadata can be listed.
func emptyModelsMessage(catalog Catalog) string {
	if catalog != nil {
		models := catalog.ModelCount()
		actions := catalog.ActionCount()

		if models > 0 || actions > 0 {
			return fmt.Sprintf("no model metadata available (catalog reports %d models, %d actions)", models, actions)
		}
	}

	return "no models registered"
}

// findModelMetadata resolves a model name exactly first, then case-insensitively.
func findModelMetadata(models []ModelMetadata, query string) (ModelMetadata, bool) {
	for _, meta := range models {
		if meta.Name == query {
			return meta, true
		}
	}

	for _, meta := range models {
		if strings.EqualFold(meta.Name, query) {
			return meta, true
		}
	}

	return ModelMetadata{}, false
}

// dashIfEmpty returns "-" for blank metadata fields so listings stay aligned
// and explicit.
func dashIfEmpty(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}

	return value
}

// countNoun picks singular or plural for a count label.
func countNoun(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}

	return plural
}

// formatCommandHelp renders one command's name, aliases, usage, and
// description for :help output.
func formatCommandHelp(cmd Command) string {
	display := ":" + cmd.Name
	if len(cmd.Aliases) > 0 {
		aliases := make([]string, len(cmd.Aliases))
		for i, alias := range cmd.Aliases {
			aliases[i] = ":" + alias
		}

		display += " (" + strings.Join(aliases, ", ") + ")"
	}

	if cmd.Usage != "" {
		display += " " + cmd.Usage
	}

	if cmd.Description == "" {
		return display
	}

	return display + "  " + cmd.Description
}
