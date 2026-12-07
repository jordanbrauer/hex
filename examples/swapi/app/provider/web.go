package provider

import (
	"github.com/jordanbrauer/hex/web/provider"
)

// Web wires an HTTP server (echo). Routes are not registered here —
// app/provider/routes.go owns route registration, and `hex make
// controller` wires new handlers into that file above the
// `// hex:routes` marker. Use Configure on the returned provider for
// server-level tweaks (middleware, health hooks).
func Web() *provider.Provider {
	return &provider.Provider{
		Namespace: "server",
		PublicDir: "public",
	}
}
