package repl_test

import (
	_ "embed"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/repl"
	"github.com/jordanbrauer/hex/tui/markup"
)

//go:embed testdata/custom_layout.xml
var customLayoutXML string

func TestDefaultLayout_parsesMarkupLayout(t *testing.T) {
	layout := repl.DefaultLayout()
	if layout == nil {
		t.Fatal("DefaultLayout returned nil")
	}

	if layout.Root == nil || layout.Root.Tag != "screen" {
		t.Fatalf("default layout root = %+v, want <screen>", layout.Root)
	}

	panel := layout.Node("browser")
	if panel == nil || panel.Tag != "panel" || panel.Kind != markup.NodeComponent {
		t.Fatalf("default layout browser panel = %+v, want panel component", panel)
	}

	rendered := layout.Render(markup.LayoutContent{
		Components: map[string]string{
			"hud":        "hud",
			"transcript": "transcript",
			"input":      "input",
			"keyhints":   "keyhints",
		},
	}, 40, 6)

	for _, want := range []string{"hud", "transcript", "input", "keyhints"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("default layout render missing %q:\n%s", want, rendered)
		}
	}

	if lines := strings.Split(rendered, "\n"); len(lines) != 6 {
		t.Errorf("default layout height = %d lines, want 6:\n%s", len(lines), rendered)
	}
}

func TestConfigurableLayout_fullViewUsesSuppliedMarkupLayout(t *testing.T) {
	layout, err := markup.ParseLayout(customLayoutXML)
	if err != nil {
		t.Fatalf("ParseLayout custom fixture: %v", err)
	}

	m := repl.New(repl.Options{
		AppName:   "shop",
		Env:       "test",
		Layout:    layout,
		ViewMode:  repl.ViewFull,
		Width:     50,
		Height:    6,
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, "hello")

	view := plainView(m)
	if !strings.Contains(view, "app: shop") {
		t.Errorf("custom layout missing HUD:\n%s", view)
	}

	if !strings.Contains(view, "hello") {
		t.Errorf("custom layout missing transcript/input:\n%s", view)
	}

	if strings.Contains(view, "Ctrl+O") {
		t.Errorf("custom layout without keyhints should not render default keyhints:\n%s", view)
	}

	if lines := strings.Split(view, "\n"); len(lines) != 6 {
		t.Errorf("custom layout height = %d lines, want 6:\n%s", len(lines), view)
	}
}

func TestFullView_includesHUDTranscriptInputAndKeyHints(t *testing.T) {
	m := repl.New(repl.Options{
		Prompt:    "> ",
		AppName:   "shop",
		Env:       "test",
		ViewMode:  repl.ViewFull,
		Width:     60,
		Height:    8,
		Evaluator: repl.EchoEvaluator(),
	})

	m = submitLine(t, m, "hello")

	view := plainView(m)
	for _, want := range []string{"app: shop", "env: test", "mode: default", "hello", "> ", "Ctrl+O"} {
		if !strings.Contains(view, want) {
			t.Errorf("full view missing %q:\n%s", want, view)
		}
	}

	if lines := strings.Split(view, "\n"); len(lines) != 8 {
		t.Errorf("full view height = %d lines, want 8:\n%s", len(lines), view)
	}
}
