// Package jade wires github.com/jordanbrauer/jade into hex/view as a
// template Preprocessor.
//
// Jade (renamed Pug in the JS world) is an indentation-based templating
// language. The compiler transpiles Pug/Jade source to html/template-compatible
// source at runtime, so hex/view can render it through its existing pipeline
// (Render / Partial / echo.Renderer) alongside plain .gotmpl files. `.pug` is
// the canonical extension and `.jade` is a compatibility alias.
//
// New builds an FS-aware compiler whose include and extends directives resolve
// through the supplied fs.FS, including merged theme overlays:
//
//	import (
//	    "github.com/jordanbrauer/hex/view"
//	    viewjade "github.com/jordanbrauer/hex/view/jade"
//	)
//
//	compiler := viewjade.New(webViews)
//	engine, err := view.New(webViews,
//	    view.WithExtension(".gotmpl"),          // keep supporting plain templates
//	    view.WithPreprocessor(".pug", compiler.Preprocess),
//	    view.WithPreprocessor(".jade", compiler.Preprocess),  // alias coverage
//	)
//
// From handlers, reference the template by its path relative to the
// view root without the extension:
//
//	c.Render(http.StatusOK, "pages/home", data)
//
// The engine finds either "pages/home.pug", "pages/home.jade" or
// "pages/home.gotmpl"; whichever exists is loaded, transpiled if needed, and
// rendered. The package-level Preprocess function remains compatible for
// callers with no include/extends files and resolves includes against the OS
// filesystem, matching the upstream Parse API.
package jade

import (
	"io/fs"

	"github.com/jordanbrauer/jade"
)

// Compiler is the FS-aware Pug/Jade compiler from github.com/jordanbrauer/jade.
type Compiler = jade.Compiler

// Option configures a Compiler.
type Option = jade.Option

// New builds an FS-aware compiler over fsys. Include and extends paths resolve
// relative to the containing template through fsys, so an embed.FS, os.DirFS
// or merged theme overlay all work. A nil filesystem falls back to the OS
// filesystem, matching package-level Preprocess.
func New(fsys fs.FS, opts ...Option) *Compiler {
	return jade.New(fsys, opts...)
}

// WithDir scopes the compiler to dir inside its filesystem, matching
// view.WithDir: template names passed to Compile or Preprocess resolve
// relative to dir and includes/extends resolve relative to the containing
// template.
func WithDir(dir string) Option {
	return jade.WithDir(dir)
}
