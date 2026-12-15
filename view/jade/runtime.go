package jade

import (
	"html/template"

	"github.com/jordanbrauer/jade"
)

// RuntimeFuncMap returns the template funcs Jade/Pug-compiled templates need
// at render time: safeHTML for explicit unescaped output, arithmetic and
// ternary helpers, list for rest mixin parameters, spreadAttrs for
// &attributes maps, and xmlText/xmlAttr for XML output mode. Merge this map
// with app and script funcs through MergeFuncs before parsing templates.
func RuntimeFuncMap() template.FuncMap {
	return jade.RuntimeFuncMap()
}

// MergeFuncs returns a fresh FuncMap combining the Jade/Pug runtime funcs with
// the supplied layers. Later layers win on a name collision, so app funcs can
// override a runtime helper and callers never mutate the runtime map itself.
func MergeFuncs(layers ...template.FuncMap) template.FuncMap {
	out := RuntimeFuncMap()

	for _, layer := range layers {
		for name, fn := range layer {
			out[name] = fn
		}
	}

	return out
}

// Preprocess is a view.Preprocessor that runs Jade/Pug source through
// github.com/jordanbrauer/jade and returns the resulting html/template string.
// name is the template's path relative to the view root (used by the compiler
// in error messages). Package-level Preprocess resolves includes and extends
// against the OS filesystem; callers using an embedded or overlay fs.FS should
// build a compiler with New and bind its Preprocess method instead.
func Preprocess(name string, source []byte) (string, error) {
	return jade.Preprocess(name, source)
}
