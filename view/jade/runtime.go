package jade

import (
	"html/template"

	"github.com/Joker/jade"
)

// RuntimeFuncMap returns the template funcs Jade/Pug-compiled templates need
// at render time. Joker/jade v1.1.3 emits ordinary html/template actions and
// builtins, so the map is empty today; wiring callers merge it with app and
// script funcs through MergeFuncs so a compiler that emits runtime helpers can
// supply them without changing the engine construction path.
func RuntimeFuncMap() template.FuncMap {
	return template.FuncMap{}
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

// Preprocess is a view.Preprocessor that runs Jade source through
// github.com/Joker/jade and returns the resulting html/template
// string. name is the template's path relative to the view root
// (used by Jade in error messages).
func Preprocess(name string, source []byte) (string, error) {
	return jade.Parse(name, source)
}
