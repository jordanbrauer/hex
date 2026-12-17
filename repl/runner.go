package repl

import (
	tea "github.com/charmbracelet/bubbletea"
)

// EchoEvaluator returns a minimal Evaluator that echoes each submitted line as
// output. It lets hosts and tests run the component or standalone runner
// without wiring a language runtime.
func EchoEvaluator() Evaluator {
	return EvaluatorFunc(func(_, line string) Result {
		return Result{Output: line}
	})
}

// Run runs the standalone REPL in a Bubble Tea program. It wraps New(opts), so
// the default view is compact inline transcript/prompt/input, Ctrl+O toggles
// the full markup layout/HUD, and Ctrl+B toggles the hidden model/action
// browser panel in full view. Extra program options are forwarded to
// tea.NewProgram (input, output, context, and so on).
func Run(opts Options, programOpts ...tea.ProgramOption) error {
	model := New(opts)
	_, err := tea.NewProgram(model, programOpts...).Run()

	return err
}
