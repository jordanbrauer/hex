package repl

import (
	"errors"
	"fmt"
	"strings"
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
}

// CommandResult is what a colon command returns to the component.
type CommandResult struct {
	// Output is normal output appended to the transcript.
	Output string
	// Err is error output appended to the transcript.
	Err string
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
// owns built-in commands plus Go/Lua-registered extension commands.
type CommandRegistry struct {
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

// Register adds a command and its aliases. Names must be non-empty, unique,
// and have non-nil handlers.
func (r *CommandRegistry) Register(cmd Command) error {
	name := normalizeCommandName(cmd.Name)
	if name == "" {
		return errors.New("repl: command name cannot be empty")
	}

	if cmd.Handler == nil {
		return fmt.Errorf("repl: command %q has nil handler", name)
	}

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
// commands produce an error result.
func (r *CommandRegistry) Execute(ctx CommandContext, line string) CommandResult {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return CommandResult{}
	}

	name := normalizeCommandName(fields[0])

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

		for _, cmd := range r.commands {
			if strings.HasPrefix(cmd.Name, prefix) {
				display := ":" + cmd.Name
				if cmd.Description != "" {
					display += " — " + cmd.Description
				}

				candidates = append(candidates, Candidate{
					Text:    ":" + cmd.Name,
					Display: display,
					Kind:    "command",
				})
			}
		}

		return candidates, 0, true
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
	_ = r.Register(Command{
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

			lines := make([]string, 0, len(r.commands))
			for _, cmd := range r.commands {
				lines = append(lines, formatCommandHelp(cmd))
			}

			return CommandResult{Output: strings.Join(lines, "\n")}
		},
	})
	_ = r.Register(Command{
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
				if seen[key] || !strings.HasPrefix(name, prefix) {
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

			return cands
		},
	})
	_ = r.Register(Command{
		Name:        "env",
		Description: "Show app, environment, mode, and catalog metadata",
		Handler: func(ctx CommandContext, _ []string) CommandResult {
			lines := make([]string, 0, 5)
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

			lines = append(lines, "mode: "+mode)

			if ctx.Catalog != nil {
				lines = append(lines,
					fmt.Sprintf("models: %d", ctx.Catalog.ModelCount()),
					fmt.Sprintf("actions: %d", ctx.Catalog.ActionCount()),
				)
			}

			return CommandResult{Output: strings.Join(lines, "\n")}
		},
	})
	_ = r.Register(Command{
		Name:        "reset",
		Description: "Reset the REPL session state",
		Handler: func(_ CommandContext, _ []string) CommandResult {
			return CommandResult{Reset: true, Output: "reset: session state cleared"}
		},
	})
	_ = r.Register(Command{
		Name:        "quit",
		Aliases:     []string{"q"},
		Description: "Quit the REPL",
		Handler: func(_ CommandContext, _ []string) CommandResult {
			return CommandResult{Exit: true}
		},
	})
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
