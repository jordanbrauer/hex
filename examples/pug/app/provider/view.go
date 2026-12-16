package provider

import (
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
	viewprovider "github.com/jordanbrauer/hex/view/provider"

	"github.com/jordanbrauer/hex/examples/pug/web/views"
)

// View wires the embedded Pug views into the web server. The FS-aware Jade
// compiler resolves includes and extends through views.Files.
func View() *viewprovider.Provider {
	compiler := jade.New(views.Files)

	return &viewprovider.Provider{
		FS: views.Files,
		Options: []view.Option{
			view.WithPreprocessor(".pug", compiler.Preprocess),
			view.WithPreprocessor(".jade", compiler.Preprocess),
		},
	}
}
