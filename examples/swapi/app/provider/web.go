package provider

import (
	"os"

	"github.com/jordanbrauer/hex/web"
	"github.com/jordanbrauer/hex/web/provider"
)

// Web wires an HTTP server (echo). Routes are not registered here —
// app/provider/routes.go owns route registration, and `hex make
// controller` wires new handlers into that file above the
// `// hex:routes` marker. Use Configure on the returned provider for
// server-level tweaks (middleware, health hooks).
//
// Hand-authored public files are served at / through web.Static. Built
// frontend output belongs under /assets: configure the provider's Assets
// field once the app builds to dist/web.
func Web() *provider.Provider {
	return &provider.Provider{
		Namespace: "server",
		Configure: func(srv *web.Server) error {
			return srv.Static(web.StaticOptions{FS: os.DirFS("public"), Prefix: "/"})
		},
	}
}
