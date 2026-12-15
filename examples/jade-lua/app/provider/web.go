package provider

import (
	"github.com/jordanbrauer/hex/web"
	webprovider "github.com/jordanbrauer/hex/web/provider"

	"github.com/jordanbrauer/hex/examples/jade-lua/web/public"
)

// Web wires the Echo server and serves the hand-authored frontend assets from
// web/public at /.
func Web() *webprovider.Provider {
	return &webprovider.Provider{
		Namespace: "server",
		Configure: func(srv *web.Server) error {
			return srv.Static(web.StaticOptions{FS: public.Files, Prefix: "/"})
		},
	}
}
