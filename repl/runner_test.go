package repl_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/repl"
)

func TestRun_standaloneExitsCleanlyOnCtrlC(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := repl.Run(
		repl.Options{
			AppName:   "test",
			Evaluator: repl.EchoEvaluator(),
		},
		tea.WithContext(ctx),
		tea.WithInput(strings.NewReader("\x03")),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
		tea.WithoutSignalHandler(),
	)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
}
