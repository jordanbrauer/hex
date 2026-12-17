package repl_test

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

// resetEvaluator is a test evaluator that also implements repl.Resetter.
type resetEvaluator struct {
	resets int
	lines  []string
}

func (e *resetEvaluator) Evaluate(mode, line string) repl.Result {
	e.lines = append(e.lines, line)

	return repl.Result{Output: "eval: " + line}
}

func (e *resetEvaluator) Reset() error {
	e.resets++

	return nil
}

func TestColonCommands_helpListsBuiltinsAndDescriptions(t *testing.T) {
	eval := &resetEvaluator{}

	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
		},
		Evaluator: eval,
	})

	m = submitLine(t, m, ":help")

	view := plainView(m)
	for _, want := range []string{
		":help",
		":mode",
		":env",
		":models [model]",
		":hud",
		":keys (:keymaps)",
		":hooks",
		":reset",
		":quit",
		"Show available REPL commands",
		"Show or switch the active language mode",
		"Show app, environment, mode, view, panel, and catalog metadata",
		"List cached model metadata and actions",
		"List HUD segments with align, order, and update mode",
		"List built-in controls and registered keymaps",
		"List hook events and subscriber counts",
		"Reset the REPL session state",
		"Quit the REPL",
	} {
		if !strings.Contains(view, want) {
			t.Errorf(":help output missing %q:\n%s", want, view)
		}
	}

	if len(eval.lines) != 0 {
		t.Errorf("colon command should not reach evaluator, got %v", eval.lines)
	}
}

func TestColonCommands_modeShowsSwitchesAndValidates(t *testing.T) {
	var seenMode string

	m := repl.New(repl.Options{
		AppName: "shop",
		Env:     "local",
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
			{Name: "fennel", Aliases: []string{"fnl"}, Prompt: "fnl> "},
		},
		Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
			seenMode = mode

			return repl.Result{}
		}),
	})

	m = submitLine(t, m, ":mode")
	if view := plainView(m); !strings.Contains(view, "mode: teal") || !strings.Contains(view, "available: teal, lua, fennel") {
		t.Errorf(":mode listing wrong:\n%s", view)
	}

	m = submitLine(t, m, ":mode lua")

	if got := m.CurrentMode(); got != "lua" {
		t.Fatalf("CurrentMode = %q, want lua", got)
	}

	m = submitLine(t, m, ":mode TL")

	if got := m.CurrentMode(); got != "teal" {
		t.Fatalf(":mode TL CurrentMode = %q, want teal", got)
	}

	m = submitLine(t, m, ":mode fnl")

	if got := m.CurrentMode(); got != "fennel" {
		t.Fatalf(":mode fnl CurrentMode = %q, want fennel", got)
	}

	m = submitLine(t, m, "x = 1")
	if seenMode != "fennel" {
		t.Errorf("evaluator mode = %q, want fennel", seenMode)
	}

	m = submitLine(t, m, ":reset")
	m = submitLine(t, m, ":env")
	if view := plainView(m); !strings.Contains(view, "mode: fennel") {
		t.Errorf(":env should report canonical mode after alias switch:\n%s", view)
	}

	m = submitLine(t, m, ":mode nope")
	if view := plainView(m); !strings.Contains(view, "unknown mode") || !strings.Contains(view, "available: teal, lua, fennel") {
		t.Errorf("invalid mode should error with available list:\n%s", view)
	}
}

func TestColonCommands_modeSingleModeReportsDefaultAndErrorsOnSwitch(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, ":mode")
	if view := plainView(m); !strings.Contains(view, "mode: default") || strings.Contains(view, "available:") {
		t.Errorf("single-mode :mode listing wrong:\n%s", view)
	}

	m = press(t, m, tea.KeyRunes, 'f')
	if got := m.CurrentMode(); got != "" {
		t.Errorf("single-mode CurrentMode = %q, want empty", got)
	}

	if got := inputValue(t, m, "> "); got != "f" {
		t.Errorf("single-mode input = %q, want f", got)
	}

	m = press(t, m, tea.KeyBackspace)
	m = submitLine(t, m, ":mode lua")
	if view := plainView(m); !strings.Contains(view, "unknown mode") || !strings.Contains(view, "no switchable modes configured") {
		t.Errorf("single-mode :mode switch error wrong:\n%s", view)
	}
}

func TestColonCommands_envShowsMetadata(t *testing.T) {
	catalog := &fakeCatalog{models: 3, actions: 7}

	m := repl.New(repl.Options{
		AppName:   "shop",
		Env:       "staging",
		Modes:     []repl.Mode{{Name: "lua", Prompt: "lua> "}},
		Catalog:   catalog,
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, ":env")

	view := plainView(m)
	for _, want := range []string{
		"app: shop",
		"env: staging",
		"mode: lua",
		"models: 3",
		"actions: 7",
	} {
		if !strings.Contains(view, want) {
			t.Errorf(":env output missing %q:\n%s", want, view)
		}
	}
}

func TestColonCommands_resetClearsSessionAndResetsEvaluator(t *testing.T) {
	eval := &resetEvaluator{}

	m := repl.New(repl.Options{
		AppName:   "shop",
		Evaluator: eval,
	})

	m = submitLine(t, m, "keep me")
	if len(m.History()) != 1 {
		t.Fatalf("history should have one entry before reset")
	}

	m = submitLine(t, m, ":reset")

	view := plainView(m)
	if strings.Contains(view, "eval: keep me") {
		t.Errorf("reset should clear transcript:\n%s", view)
	}

	if !strings.Contains(view, "reset: session state cleared") {
		t.Errorf("reset output missing:\n%s", view)
	}

	if len(m.History()) != 0 || len(m.Submissions()) != 0 {
		t.Errorf("reset should clear history and submissions; history=%v submissions=%v", m.History(), m.Submissions())
	}

	if eval.resets != 1 {
		t.Errorf("evaluator resets = %d, want 1", eval.resets)
	}
}

func TestColonCommands_quitAndAliasExit(t *testing.T) {
	for _, cmd := range []string{":quit", ":q"} {
		t.Run(cmd, func(t *testing.T) {
			m := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})
			m = typeString(t, m, cmd)

			newModel, teaCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			_ = newModel

			if !emittedQuit(teaCmd) {
				t.Errorf("%s should schedule tea.Quit", cmd)
			}
		})
	}
}

func TestColonCommands_unknownReportsError(t *testing.T) {
	m := repl.New(repl.Options{Evaluator: repl.EchoEvaluator()})
	m = submitLine(t, m, ":does-not-exist")

	if view := plainView(m); !strings.Contains(view, "unknown command :does-not-exist") {
		t.Errorf("unknown command error missing:\n%s", view)
	}
}

func TestColonCommands_extensionAndAliasSeam(t *testing.T) {
	m := repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{
			{
				Name:        "greet",
				Aliases:     []string{"hi"},
				Description: "Greet someone",
				Handler: func(ctx repl.CommandContext, args []string) repl.CommandResult {
					return repl.CommandResult{Output: "hello " + strings.Join(args, " ")}
				},
			},
		},
	})

	m = submitLine(t, m, ":greet world")
	if view := plainView(m); !strings.Contains(view, "hello world") {
		t.Errorf("custom command output missing:\n%s", view)
	}

	m = submitLine(t, m, ":hi team")
	if view := plainView(m); !strings.Contains(view, "hello team") {
		t.Errorf("custom command alias output missing:\n%s", view)
	}

	var seen []string
	err := m.RegisterCommand(repl.Command{
		Name:        "ping",
		Description: "Ping",
		Handler: func(ctx repl.CommandContext, args []string) repl.CommandResult {
			seen = append(seen, strings.Join(args, ","))

			return repl.CommandResult{Output: "pong"}
		},
	})
	if err != nil {
		t.Fatalf("RegisterCommand: %v", err)
	}

	m = submitLine(t, m, ":ping a b")
	if view := plainView(m); !strings.Contains(view, "pong") {
		t.Errorf("runtime-registered command output missing:\n%s", view)
	}

	if len(seen) != 1 || seen[0] != "a,b" {
		t.Errorf("runtime command args = %v, want [a,b]", seen)
	}

	if err := m.RegisterCommand(repl.Command{
		Name:    "ping",
		Handler: func(repl.CommandContext, []string) repl.CommandResult { return repl.CommandResult{} },
	}); err == nil {
		t.Error("duplicate command registration should fail")
	}
}

func TestCommandCompletion_colonNamesAndModeArguments(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
			{Name: "fennel", Prompt: "fnl> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = typeString(t, m, ":he")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "tl> "); got != ":help" {
		t.Errorf("command name completion = %q, want :help", got)
	}

	m = repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
			{Name: "fennel", Prompt: "fnl> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = typeString(t, m, ":mode l")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "tl> "); got != ":mode lua" {
		t.Errorf("mode arg completion = %q, want :mode lua", got)
	}
}

func TestCommandCompletion_modeAliases(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
			{Name: "fennel", Aliases: []string{"fnl"}, Prompt: "fnl> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = typeString(t, m, ":mode fn")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "tl> "); got != ":mode fnl" {
		t.Errorf("mode alias completion = %q, want :mode fnl", got)
	}

	m = repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
			{Name: "fennel", Aliases: []string{"fnl"}, Prompt: "fnl> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = typeString(t, m, ":mode t")
	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "tl> "); got != ":mode teal" {
		t.Fatalf("first mode completion = %q, want :mode teal", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "tl> "); got != ":mode tl" {
		t.Errorf("second mode completion = %q, want :mode tl", got)
	}
}

func TestCommandCompletion_cyclesMultipleMatches(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Prompt: "tl> "},
			{Name: "tcl", Prompt: "tcl> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = typeString(t, m, ":mode t")
	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "tl> "); got != ":mode teal" {
		t.Fatalf("first mode completion = %q, want :mode teal", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "tl> "); got != ":mode tcl" {
		t.Errorf("second mode completion = %q, want :mode tcl", got)
	}
}

func TestCommandCompletion_customArgumentCompleter(t *testing.T) {
	m := repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{
			{
				Name:        "pick",
				Description: "Pick a value",
				Handler: func(repl.CommandContext, []string) repl.CommandResult {
					return repl.CommandResult{}
				},
				Complete: func(ctx repl.CommandContext, args []string, prefix string) []repl.Candidate {
					var cands []repl.Candidate

					for _, value := range []string{"alpha", "beta"} {
						if strings.HasPrefix(value, prefix) {
							cands = append(cands, repl.Candidate{Text: value, Kind: "value"})
						}
					}

					return cands
				},
			},
		},
	})

	m = typeString(t, m, ":pick al")
	m = press(t, m, tea.KeyTab)

	if got := inputValue(t, m, "> "); got != ":pick alpha" {
		t.Errorf("custom arg completion = %q, want :pick alpha", got)
	}
}

func TestCommandCompletion_fuzzyMatchesCommandNamesWithRankingAndTies(t *testing.T) {
	noop := func(repl.CommandContext, []string) repl.CommandResult { return repl.CommandResult{} }

	m := repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{
			{Name: "ztie_b", Handler: noop},
			{Name: "ztie_a", Handler: noop},
			{Name: "xzqx", Handler: noop},
			{Name: "zq_extra", Handler: noop},
			{Name: "z_q", Handler: noop},
			{Name: "zq", Handler: noop},
		},
	})

	cases := []struct {
		name      string
		input     string
		want      []string
		wantStart int
	}{
		{
			name:  "exact prefix substring subsequence",
			input: ":zq",
			want:  []string{":zq", ":zq_extra", ":xzqx", ":z_q"},
		},
		{
			name:  "case-normalized query",
			input: ":ZQ",
			want:  []string{":zq", ":zq_extra", ":xzqx", ":z_q"},
		},
		{
			name:  "stable registration ties",
			input: ":tie",
			want:  []string{":ztie_b", ":ztie_a"},
		},
		{
			name:  "no match",
			input: ":nonexistent",
			want:  []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cands, start, handled := m.Commands().Complete(repl.CommandContext{}, tc.input, len(tc.input))
			if !handled {
				t.Fatal("colon command input should be handled")
			}

			if start != tc.wantStart {
				t.Errorf("prefixStart = %d, want %d", start, tc.wantStart)
			}

			got := make([]string, len(cands))
			for i, cand := range cands {
				got[i] = cand.Text

				if cand.Kind != "command" {
					t.Errorf("candidate %q kind = %q, want command", cand.Text, cand.Kind)
				}
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("candidates = %v, want %v", got, tc.want)
			}

			if _, _, handled := m.Commands().Complete(repl.CommandContext{}, "zq", 2); handled {
				t.Error("non-colon input should not be handled by command completion")
			}
		})
	}
}

func TestCommandCompletion_fuzzyMatchesModeArgumentsWithRankingAndTies(t *testing.T) {
	m := repl.New(repl.Options{
		Modes: []repl.Mode{
			{Name: "teal", Aliases: []string{"tl"}, Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
			{Name: "fennel", Aliases: []string{"fnl"}, Prompt: "fnl> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	ctx := repl.CommandContext{
		Modes: []string{"teal", "lua", "fennel"},
		ModeAliases: map[string][]string{
			"teal":   {"tl"},
			"fennel": {"fnl"},
		},
	}

	cases := []struct {
		name      string
		input     string
		want      []string
		wantStart int
	}{
		{
			name:      "interior fragment ranks substring ahead of subsequence",
			input:     ":mode el",
			want:      []string{"fennel", "teal"},
			wantStart: 6,
		},
		{
			name:      "case-normalized argument query",
			input:     ":mode EL",
			want:      []string{"fennel", "teal"},
			wantStart: 6,
		},
		{
			name:      "interior fragment single match",
			input:     ":mode nn",
			want:      []string{"fennel"},
			wantStart: 6,
		},
		{
			name:      "equal-score ties keep mode order",
			input:     ":mode e",
			want:      []string{"teal", "fennel"},
			wantStart: 6,
		},
		{
			name:      "no match",
			input:     ":mode zzz",
			want:      []string{},
			wantStart: 6,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cands, start, handled := m.Commands().Complete(ctx, tc.input, len(tc.input))
			if !handled {
				t.Fatal("colon mode input should be handled")
			}

			if start != tc.wantStart {
				t.Errorf("prefixStart = %d, want %d", start, tc.wantStart)
			}

			got := make([]string, len(cands))
			for i, cand := range cands {
				got[i] = cand.Text
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("candidates = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCommandCompletion_fuzzyPrefixReplacementCyclingAndSingleCandidate(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt: "> ",
		Modes: []repl.Mode{
			{Name: "teal", Prompt: "tl> "},
			{Name: "lua", Prompt: "lua> "},
			{Name: "fennel", Prompt: "fnl> "},
		},
		Evaluator: repl.EchoEvaluator(),
	})

	m = typeString(t, m, ":mode el")
	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "tl> "); got != ":mode fennel" {
		t.Fatalf("first fuzzy mode completion = %q, want :mode fennel", got)
	}

	m = press(t, m, tea.KeyTab)
	if got := inputValue(t, m, "tl> "); got != ":mode teal" {
		t.Errorf("second fuzzy mode completion = %q, want :mode teal", got)
	}

	m = press(t, m, tea.KeyShiftTab)
	if got := inputValue(t, m, "tl> "); got != ":mode fennel" {
		t.Errorf("shift-tab fuzzy mode completion = %q, want :mode fennel", got)
	}

	noop := func(repl.CommandContext, []string) repl.CommandResult { return repl.CommandResult{} }
	single := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{
			{Name: "run_alpha", Handler: noop},
			{Name: "run_beta", Handler: noop},
		},
	})

	single = typeString(t, single, ":lph")
	single = press(t, single, tea.KeyTab)
	if got := inputValue(t, single, "> "); got != ":run_alpha" {
		t.Errorf("single fuzzy command completion = %q, want :run_alpha", got)
	}

	single = press(t, single, tea.KeyTab)
	if got := inputValue(t, single, "> "); got != ":run_alpha" {
		t.Errorf("single-candidate second tab = %q, want :run_alpha", got)
	}
}

func TestCommandCompletion_colonInputsDoNotFallBackToEvaluator(t *testing.T) {
	var colonCalls int

	colon := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			colonCalls++

			return []repl.Candidate{{Text: "evaluator_match"}}, 0
		},
	})

	colon = typeString(t, colon, ":nonexistent")
	colon = press(t, colon, tea.KeyTab)

	if got := inputValue(t, colon, "> "); got != ":nonexistent" {
		t.Errorf("colon no-match completion changed input to %q", got)
	}

	if colonCalls != 0 {
		t.Errorf("colon input called evaluator completer %d times, want 0", colonCalls)
	}

	var plainCalls int

	plain := repl.New(repl.Options{
		Prompt:    "> ",
		Evaluator: repl.EchoEvaluator(),
		Completer: func(_, _ string, _ int) ([]repl.Candidate, int) {
			plainCalls++

			return []repl.Candidate{{Text: "evaluator_match"}}, 0
		},
	})

	plain = typeString(t, plain, "zq")
	plain = press(t, plain, tea.KeyTab)

	if got := inputValue(t, plain, "> "); got != "evaluator_match" {
		t.Errorf("non-colon completion = %q, want evaluator_match", got)
	}

	if plainCalls != 1 {
		t.Errorf("non-colon input called evaluator completer %d times, want 1", plainCalls)
	}
}
