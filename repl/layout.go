package repl

import (
	_ "embed"

	"github.com/jordanbrauer/hex/tui/markup"
)

// defaultLayoutXML is the embedded full-screen REPL layout. It uses the
// slot-based layout DSL from hex/tui/markup so hosts can override it with
// their own layout without changing the component.
//
//go:embed default_layout.xml
var defaultLayoutXML string

// defaultLayout is parsed once at package initialization. A malformed
// embedded layout is a build/test failure, not a runtime condition.
var defaultLayout = mustParseLayout(defaultLayoutXML)

// mustParseLayout parses the embedded default layout, panicking if the
// checked-in XML is invalid.
func mustParseLayout(src string) *markup.Layout {
	layout, err := markup.ParseLayout(src)
	if err != nil {
		panic("repl: invalid embedded default layout: " + err.Error())
	}

	return layout
}

// DefaultLayout returns the embedded markup layout used by full view mode.
// Hosts may pass their own parsed layout through Options.Layout.
func DefaultLayout() *markup.Layout {
	return defaultLayout
}
