package progress_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/tui/components/progress"
)

var errBoom = errors.New("boom")

// headless runs the bar without a TTY: no input, output discarded.
func headless() progress.Option {
	return progress.WithProgramOptions(
		tea.WithInput(nil),
		tea.WithOutput(io.Discard),
	)
}

func TestRun_returnsTheActionsError(t *testing.T) {
	err := progress.Run("Deploy", 1, func(s *progress.Sender) error {
		return errBoom
	}, headless())

	if !errors.Is(err, errBoom) {
		t.Errorf("Run() = %v, want the action's error", err)
	}
}

func TestRun_completesWhileReportingProgress(t *testing.T) {
	err := progress.Run("Deploy", 3, func(s *progress.Sender) error {
		for i, step := range []string{"build", "migrate", "seed"} {
			s.Step(i+1, step)
			s.Output("running " + step)
			s.ItemDone(step)
		}

		return nil
	}, headless(), progress.WithOutput(2))

	if err != nil {
		t.Errorf("Run() = %v, want nil on success", err)
	}
}

func TestSender_aggregatesItemFailuresIntoASummary(t *testing.T) {
	var (
		failures []progress.Failure
		summary  error
	)

	err := progress.Run("Deploy", 2, func(s *progress.Sender) error {
		s.ItemErr("migrate", "relation already exists")
		s.ItemErr("seed", "line one\nline two")

		failures = s.Failures()
		summary = s.Err()

		return nil
	}, headless())

	if err != nil {
		t.Fatalf("Run() = %v, want nil (failures are reported via Sender, not Run)", err)
	}

	if len(failures) != 2 || failures[0].Label != "migrate" || failures[1].Label != "seed" {
		t.Errorf("Failures() = %v, want [migrate seed]", failures)
	}

	if summary == nil || !strings.Contains(summary.Error(), "2 item(s) failed: migrate, seed") {
		t.Errorf("Err() = %v, want summary naming both failures", summary)
	}
}

func TestSender_reportsNoErrorWhenNothingFailed(t *testing.T) {
	var summary error

	_ = progress.Run("Deploy", 1, func(s *progress.Sender) error {
		s.Step(1, "only")
		s.ItemDone("only")
		summary = s.Err()

		return nil
	}, headless())

	if summary != nil {
		t.Errorf("Err() = %v, want nil with no failures", summary)
	}
}

func TestSender_outputIsSafeWithoutAnOutputWindow(t *testing.T) {
	err := progress.Run("Deploy", 1, func(s *progress.Sender) error {
		s.Output("dropped — no window configured")

		return nil
	}, headless())

	if err != nil {
		t.Errorf("Run() = %v, want Output to be a safe no-op without WithOutput", err)
	}
}

func TestModel_interruptKeysQuit(t *testing.T) {
	keys := map[string]tea.KeyMsg{
		"ctrl+c": {Type: tea.KeyCtrlC},
		"q":      {Type: tea.KeyRunes, Runes: []rune{'q'}},
	}

	for name, key := range keys {
		t.Run(name, func(t *testing.T) {
			var m progress.Model

			_, cmd := m.Update(key)

			if cmd == nil {
				t.Fatalf("%s returned nil cmd, want tea.Quit", name)
			}

			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Errorf("%s cmd() = %T, want tea.QuitMsg", name, cmd())
			}
		})
	}
}
