package repl_test

import (
	"bytes"
	"context"
	"io"
	"regexp"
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

type runnerCatalog struct {
	models []repl.ModelMetadata
}

func (c runnerCatalog) ModelCount() int  { return len(c.models) }
func (c runnerCatalog) ActionCount() int { return 1 }
func (c runnerCatalog) Models() []repl.ModelMetadata {
	return append([]repl.ModelMetadata(nil), c.models...)
}

var runnerANSI = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

func TestRun_standaloneSupportsReverseHistorySearch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var submitted []string
	evaluator := repl.EvaluatorFunc(func(_, line string) repl.Result {
		submitted = append(submitted, line)

		return repl.Result{Output: line}
	})

	var out bytes.Buffer

	err := repl.Run(
		repl.Options{
			AppName:   "test",
			Width:     80,
			Height:    12,
			Evaluator: evaluator,
		},
		tea.WithContext(ctx),
		// Submit one line, search history for it, accept it into the input,
		// append text, submit the edited accepted line, then quit.
		tea.WithInput(strings.NewReader("one\r\x12one\r!\r\x04")),
		tea.WithOutput(&out),
		tea.WithoutSignalHandler(),
	)

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if joined := strings.Join(submitted, ","); joined != "one,one!" {
		t.Errorf("submissions = %v, want [one one!]", submitted)
	}
}

func TestRun_standaloneFullViewTogglesBrowserPanel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var out bytes.Buffer

	err := repl.Run(
		repl.Options{
			AppName: "test",
			Catalog: runnerCatalog{models: []repl.ModelMetadata{{
				Name:    "Widget",
				Table:   "widgets",
				Actions: []repl.ActionMetadata{{Name: "index", Kind: "index", Description: "List widgets"}},
			}}},
			Width:     80,
			Height:    12,
			Evaluator: repl.EchoEvaluator(),
		},
		tea.WithContext(ctx),
		tea.WithInput(strings.NewReader("\x0f\x02\x03")),
		tea.WithOutput(&out),
		tea.WithoutSignalHandler(),
	)

	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	plain := runnerANSI.ReplaceAllString(out.String(), "")
	for _, want := range []string{"Model browser", "Widget (widgets)", "- index [index] — List widgets"} {
		if !strings.Contains(plain, want) {
			t.Errorf("standalone full view output missing %q:\n%s", want, plain)
		}
	}
}
