package view

import (
	"html/template"
	"io/fs"
	"sort"
)

// Bundle is the declarative description of one view template set: the
// template filesystem (which may be an overlay), the file extensions and
// preprocessors to load, template functions, and the optional asset URL
// resolver. NewBundle is the single engine-construction seam shared by
// hex/view/provider and profile renderers such as hex/site/render, so
// extension, preprocessor, function, and asset wiring cannot drift between
// them. Later per-scope template data (m-12) extends this bundle rather than
// adding a second construction path.
type Bundle struct {
	// Templates is the template filesystem. Required.
	Templates fs.FS

	// Dir is the subdirectory within Templates to scan. Empty scans the
	// root.
	Dir string

	// Extensions are raw html/template file extensions (for example ".html"
	// and ".gotmpl"). When both Extensions and Preprocessors are empty the
	// engine keeps its default ".gotmpl" extension.
	Extensions []string

	// Preprocessors maps file extensions to source translators (for example
	// ".jade" to hex/view/jade.Preprocess). They are applied in sorted
	// extension order, after Extensions, so a preprocessor wins when both
	// name the same extension.
	Preprocessors map[string]Preprocessor

	// Funcs are template functions available to every template. When both
	// Asset and Funcs define "asset", Funcs wins.
	Funcs template.FuncMap

	// Asset resolves a template asset name to a URL and is registered as the
	// "asset" func. Nil leaves "asset" undefined unless Funcs or Options
	// supplies it, so a view with no asset set renders plain templates
	// unchanged.
	Asset func(string) string

	// Options are applied last, after every bundle field, for Markdown and
	// consumer-specific configuration.
	Options []Option
}

// NewBundle builds an Engine from b. Fields apply in a fixed order: Dir, raw
// Extensions, Preprocessors (sorted by extension), the injected Asset func,
// Funcs, then Options. Options therefore win over bundle fields, and Funcs
// overrides Asset when both define "asset".
func NewBundle(b Bundle) (*Engine, error) {
	opts := make([]Option, 0, len(b.Extensions)+len(b.Preprocessors)+len(b.Options)+3)

	if b.Dir != "" {
		opts = append(opts, WithDir(b.Dir))
	}

	for _, ext := range b.Extensions {
		opts = append(opts, WithExtension(ext))
	}

	exts := make([]string, 0, len(b.Preprocessors))
	for ext := range b.Preprocessors {
		exts = append(exts, ext)
	}

	sort.Strings(exts)

	for _, ext := range exts {
		opts = append(opts, WithPreprocessor(ext, b.Preprocessors[ext]))
	}

	if b.Asset != nil {
		opts = append(opts, WithFuncs(template.FuncMap{"asset": b.Asset}))
	}

	if len(b.Funcs) > 0 {
		opts = append(opts, WithFuncs(b.Funcs))
	}

	opts = append(opts, b.Options...)

	return New(b.Templates, opts...)
}
