package theme

import (
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
)

// ViewBundle adapts the theme into a view template bundle over its resolved
// (possibly overlay-merged) template filesystem. The bundle carries the
// theme's templates, funcs, and the site theme template formats: .html and
// .gotmpl sources plus Jade/Pug preprocessors (a theme opts into Jade/Pug by
// shipping a .jade or .pug template). The caller adds site-level funcs and the
// resolved asset URL resolver before building the engine through view.NewBundle.
// Tokens remain on the theme and are supplied to templates as render data;
// assets are resolved by the wiring layer so view stays unaware of storage.
func ViewBundle(th Theme) view.Bundle {
	b := view.Bundle{
		Templates: th.Templates(),
		Extensions: []string{
			".html",
			".gotmpl",
		},
		Preprocessors: map[string]view.Preprocessor{
			".jade": jade.Preprocess,
			".pug":  jade.Preprocess,
		},
	}

	if funcs := th.Funcs(); len(funcs) > 0 {
		b.Funcs = jade.MergeFuncs(funcs)
	} else {
		b.Funcs = jade.RuntimeFuncMap()
	}

	return b
}
