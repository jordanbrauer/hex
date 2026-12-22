// Package app wires the parity fixture's bootstrap.
package app

import (
	"context"

	"github.com/jordanbrauer/hex/examples/parity/app/provider"
)

// SystemContext returns a context carrying an admin system principal and the
// work authorizer.
func SystemContext() context.Context { return provider.SystemContext() }

// WithSystemPrincipal overlays the system principal and authorizer on ctx.
func WithSystemPrincipal(ctx context.Context) context.Context {
	return provider.WithSystemPrincipal(ctx)
}
