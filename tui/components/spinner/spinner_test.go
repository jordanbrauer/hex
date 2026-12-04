package spinner_test

import (
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/lipgloss"

	hexspinner "github.com/jordanbrauer/hex/tui/components/spinner"
)

func TestNew_usesDotAnimationAndDefaultColor(t *testing.T) {
	s := hexspinner.New()

	if got, want := len(s.Spinner.Frames), len(spinner.Dot.Frames); got != want {
		t.Errorf("frames = %d, want dot animation's %d", got, want)
	}

	if got, want := s.Style.GetForeground(), lipgloss.TerminalColor(hexspinner.DefaultColor); got != want {
		t.Errorf("foreground = %v, want DefaultColor %v", got, want)
	}
}

func TestNew_picksUpDefaultColorOverrides(t *testing.T) {
	original := hexspinner.DefaultColor
	t.Cleanup(func() { hexspinner.DefaultColor = original })

	hexspinner.DefaultColor = lipgloss.Color("99")

	s := hexspinner.New()

	if got := s.Style.GetForeground(); got != lipgloss.Color("99") {
		t.Errorf("foreground = %v, want override 99", got)
	}
}
