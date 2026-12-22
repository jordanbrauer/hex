package provider

import (
	"context"

	"github.com/jordanbrauer/hex/auth"

	"github.com/jordanbrauer/hex/examples/parity/domain/work"
)

// SystemContext returns a context carrying an admin system principal and the
// work authorizer. CLI, Lua, and MCP projections run model actions under it so
// the same policy seam applies to non-HTTP actors.
func SystemContext() context.Context {
	return WithSystemPrincipal(context.Background())
}

// WithSystemPrincipal overlays an admin system principal and work authorizer
// on ctx.
func WithSystemPrincipal(ctx context.Context) context.Context {
	authorizer, err := work.Authorizer()
	if err != nil {
		panic("parity: build authorizer: " + err.Error())
	}

	principal := auth.NewPrincipal("system", auth.KindSystem, []string{"admin"}, nil)

	return auth.WithAuthorizer(auth.WithPrincipal(ctx, principal), authorizer)
}
