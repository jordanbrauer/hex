package rbac

import (
	"context"

	"github.com/jordanbrauer/hex/auth"
)

type serviceKey struct{}

// WithService returns a context carrying the RBAC Service used by the ability
// helpers (Allow, Collection, Resource, Named, Authorize, Require). Passing
// nil leaves ctx unchanged.
func WithService(ctx context.Context, service *Service) context.Context {
	if service == nil {
		return ctx
	}

	return context.WithValue(ctx, serviceKey{}, service)
}

// ServiceFrom returns the RBAC Service stored by WithService and whether one
// was present.
func ServiceFrom(ctx context.Context) (*Service, bool) {
	if ctx == nil {
		return nil, false
	}

	service, ok := ctx.Value(serviceKey{}).(*Service)
	if !ok || service == nil {
		return nil, false
	}

	return service, true
}

// Authorize checks an RBAC permission for principal inside a typed ability
// callback. It reads the Service from ctx (WithService), returning canonical
// unauthorized for unauthenticated principals and canonical forbidden with
// safe action/resource attributes when denied or when no Service is installed
// (fail closed). Ownership/domain checks stay in Go around this call; RBAC
// never bypasses auth.Authorizer.
func Authorize(ctx context.Context, principal auth.Principal, resource, action string) error {
	if !principal.IsAuthenticated() {
		return auth.ErrUnauthorized
	}

	service, ok := ServiceFrom(ctx)
	if !ok {
		return deny(action, resource)
	}

	return service.Authorize(ctx, principal, resource, action)
}

// Require is the strict alias of Authorize for callers that prefer an explicit
// enforcement verb. It performs the same canonical unauthorized/forbidden
// checks and fails closed when no RBAC Service is in ctx.
func Require(ctx context.Context, principal auth.Principal, resource, action string) error {
	return Authorize(ctx, principal, resource, action)
}

// Allow returns an auth.PolicyFunc that checks the RBAC permission
// resource/action for the principal. Use it for collection abilities and named
// abilities, or compose it with ownership/domain checks inside a custom
// PolicyFunc. The enclosing auth.Authorizer remains the enforcement spine.
func Allow(resource, action string) auth.PolicyFunc {
	return func(ctx context.Context, principal auth.Principal) error {
		return Authorize(ctx, principal, resource, action)
	}
}

// Collection returns an auth.PolicyFunc for a collection ability that requires
// the RBAC permission resource/action. It is semantically the same as Allow
// with collection-intent naming.
func Collection(resource, action string) auth.PolicyFunc {
	return Allow(resource, action)
}

// Named returns an auth.PolicyFunc for a named ability that requires the RBAC
// permission resource/action. It is semantically the same as Allow with
// named-ability intent.
func Named(resource, action string) auth.PolicyFunc {
	return Allow(resource, action)
}

// Resource returns an auth.ResourceFunc[T] for a resource ability that
// requires the RBAC permission resource/action. It ignores the resource value
// for the RBAC decision; keep ownership/domain checks in typed Go before or
// after calling this helper, and register the result with auth.Resource[T].
func Resource[T any](resource, action string) auth.ResourceFunc[T] {
	return func(ctx context.Context, principal auth.Principal, _ *T) error {
		return Authorize(ctx, principal, resource, action)
	}
}
