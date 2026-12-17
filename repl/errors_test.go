package repl_test

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/repl"
)

func structuredConflict() *errors.Error {
	return errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}").
		With("sku", "A-1", "requested", 3).
		WithFields(errors.FieldError{
			Field:   "sku",
			Path:    []string{"items", "sku"},
			Code:    "min",
			Message: "must order at least one",
		}).
		WithDetail("warehouse", "west")
}

func TestResult_structuredErrorRendersCompactMetadataAndExposesView(t *testing.T) {
	err := structuredConflict()

	m := repl.New(repl.Options{
		Evaluator: repl.EvaluatorFunc(func(_, _ string) repl.Result {
			view := repl.ErrorViewOf(err)

			return repl.Result{Err: "error: " + view.String(), Error: view}
		}),
	})

	m = submitLine(t, m, "reserve")

	view := plainView(m)
	for _, want := range []string{
		"insufficient stock for A-1",
		"code=widget.out_of_stock",
		"kind=conflict",
		"fields: sku(min): must order at least one",
		"attrs: requested=3 sku=A-1",
		"details: warehouse=west",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("transcript missing %q:\n%s", want, view)
		}
	}

	last := m.LastError()
	if last == nil {
		t.Fatal("LastError is nil after structured error")
	}

	if last.Code != "widget.out_of_stock" || last.Kind != errors.KindConflict {
		t.Errorf("LastError code/kind = %q/%q", last.Code, last.Kind)
	}

	if len(last.Fields) != 1 || last.Fields[0].Field != "sku" {
		t.Errorf("LastError fields = %+v", last.Fields)
	}

	if last.Attrs["sku"] != "A-1" || last.Attrs["requested"] != 3 {
		t.Errorf("LastError attrs = %#v", last.Attrs)
	}
}

func TestResult_plainErrorKeepsTranscriptTextOnly(t *testing.T) {
	m := repl.New(repl.Options{
		Evaluator: repl.EvaluatorFunc(func(_, _ string) repl.Result {
			return repl.Result{Err: "plain failure"}
		}),
	})

	m = submitLine(t, m, "x")

	view := plainView(m)
	if !strings.Contains(view, "plain failure") {
		t.Errorf("transcript missing plain error:\n%s", view)
	}

	if strings.Contains(view, "code=") || strings.Contains(view, "kind=") {
		t.Errorf("legacy plain Result.Err transcript unexpectedly gained metadata:\n%s", view)
	}

	if got := repl.FormatError(fmt.Errorf("plain failure")); got != "plain failure" {
		t.Errorf("FormatError(plain) = %q, want plain failure", got)
	}
}

func TestCommandResult_structuredErrorRendersAndExposesMetadata(t *testing.T) {
	err := structuredConflict()

	m := repl.New(repl.Options{
		Evaluator: repl.EchoEvaluator(),
		Commands: []repl.Command{{
			Name: "reserve",
			Handler: func(repl.CommandContext, []string) repl.CommandResult {
				return repl.CommandResult{Error: repl.ErrorViewOf(err)}
			},
		}},
	})

	m = submitLine(t, m, ":reserve")

	view := plainView(m)
	for _, want := range []string{"insufficient stock for A-1", "code=widget.out_of_stock", "kind=conflict", "attrs:"} {
		if !strings.Contains(view, want) {
			t.Errorf("transcript missing %q:\n%s", want, view)
		}
	}

	if m.LastError() == nil || m.LastError().Code != "widget.out_of_stock" {
		t.Errorf("LastError = %+v", m.LastError())
	}
}

func TestHooks_canonicalErrorsRenderStructuredMetadata(t *testing.T) {
	hooks := repl.NewHookRegistry()
	if err := hooks.On(repl.EventSubmit, func(repl.HookEvent) error {
		return errors.Forbidden("widget.denied", "denied by policy").
			With("reason", "role").
			WithFields(errors.FieldError{Field: "role", Code: "required", Message: "role is required"})
	}); err != nil {
		t.Fatalf("hooks.On: %v", err)
	}

	m := repl.New(repl.Options{
		Hooks:     hooks,
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, "hello")

	view := plainView(m)
	for _, want := range []string{
		"denied by policy",
		"code=widget.denied",
		"kind=forbidden",
		"fields: role(required): role is required",
		"attrs: reason=role",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("transcript missing %q:\n%s", want, view)
		}
	}

	if m.LastError() == nil || m.LastError().Kind != errors.KindForbidden {
		t.Errorf("LastError = %+v", m.LastError())
	}
}

func TestModel_panickingEvaluatorCommandKeymapAndHookDoNotCrashUI(t *testing.T) {
	hooks := repl.NewHookRegistry()
	if err := hooks.On(repl.EventStart, func(repl.HookEvent) error {
		panic("start hook panic")
	}); err != nil {
		t.Fatalf("hooks.On: %v", err)
	}

	keymaps := repl.NewKeymapRegistry()
	if err := keymaps.Register("ctrl-g", func(repl.CommandContext) repl.CommandResult {
		panic("keymap panic")
	}); err != nil {
		t.Fatalf("keymaps.Register: %v", err)
	}

	m := repl.New(repl.Options{
		Hooks:   hooks,
		Keymaps: keymaps,
		Commands: []repl.Command{{
			Name: "explode",
			Handler: func(repl.CommandContext, []string) repl.CommandResult {
				panic("command panic")
			},
		}},
		Evaluator: repl.EvaluatorFunc(func(mode, line string) repl.Result {
			if line == "panic" {
				panic("evaluator panic")
			}

			return repl.Result{Output: "ok:" + line}
		}),
	})

	m = submitLine(t, m, ":explode")
	if view := plainView(m); !strings.Contains(view, "command panic") || !strings.Contains(view, "kind=internal") {
		t.Errorf("command panic not surfaced:\n%s", view)
	}

	m = press(t, m, tea.KeyCtrlG)
	if view := plainView(m); !strings.Contains(view, "keymap panic") || !strings.Contains(view, "kind=internal") {
		t.Errorf("keymap panic not surfaced:\n%s", view)
	}

	m = submitLine(t, m, "panic")
	if view := plainView(m); !strings.Contains(view, "evaluator panic") || !strings.Contains(view, "kind=internal") {
		t.Errorf("evaluator panic not surfaced:\n%s", view)
	}

	m = submitLine(t, m, "alive")
	if view := plainView(m); !strings.Contains(view, "ok:alive") {
		t.Errorf("REPL did not survive panics:\n%s", view)
	}
}
