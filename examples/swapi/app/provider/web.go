package provider

import (
	"github.com/jordanbrauer/hex/web/provider"
)

// Web wires an HTTP server (echo). Routes are not registered here —
// app/provider/routes.go owns route registration, and `hex make
// controller` wires new handlers into that file above the
// `// hex:routes` marker.
//
// The built frontend (dist/web, written by `just build-fe`) is mounted
// under /assets from the configured disk; hand-authored files in
// web/public serve at /.
//
// The `// hex:web-provider` marker inside the provider literal is where
// `hex make frontend` wires the asset set and public mount. Keep it on
// its own line.
func Web() *provider.Provider {
	return &provider.Provider{
		Namespace:  "server",
		AssetsFrom: assetsFromDisk,
		Configure:  publicFiles,
		// hex:web-provider
	}
}
