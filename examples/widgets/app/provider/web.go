package provider

import (
	"github.com/jordanbrauer/hex/web/provider"
)

// Web wires an Echo-backed *web.Server into the container as "http". The model
// HTTP projection mounts its routes and OpenAPI document on this server.
func Web() *provider.Provider {
	return &provider.Provider{}
}
