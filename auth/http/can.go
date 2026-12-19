package authhttp

import (
	"context"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/auth"
)

// ResourceLoader loads the resource an instance route operates on before
// authorization runs. It should return a canonical not-found error for a
// missing resource so the route returns 404 before an ownership denial (403).
// Any non-nil error short-circuits the route and reaches the shared error
// boundary unchanged.
type ResourceLoader[T any] func(c *echo.Context) (*T, error)

type loadedResourceKey[T any] struct{}

// Can returns Echo middleware that loads a resource with load and then
// authorizes ability against the loaded *T using auth.Can. Loading happens
// before authorization, so a missing resource returned by load becomes 404
// before an unauthenticated (401) or denied (403) decision. A nil loader
// returns canonical unauthorized for a nil request; a loader that returns
// (nil, nil) reaches auth.Can's nil-resource rejection without invoking a
// policy callback.
//
// The loaded resource is stored in the request context and can be read by the
// downstream handler with ResourceFrom[T], avoiding a second fetch. Policy
// callback errors are canonicalized by auth.Can with safe action/resource
// metadata and never expose policy internals.
func Can[T any](ability string, load ResourceLoader[T]) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c == nil || c.Request() == nil {
				return auth.ErrUnauthorized
			}

			if load == nil {
				return auth.ErrUnauthorized
			}

			resource, err := load(c)
			if err != nil {
				return err
			}

			req := c.Request()
			ctx := req.Context()

			if err := auth.Can(ctx, ability, resource); err != nil {
				return err
			}

			ctx = context.WithValue(ctx, loadedResourceKey[T]{}, resource)
			c.SetRequest(req.WithContext(ctx))

			return next(c)
		}
	}
}

// CanNamed returns Echo middleware that authorizes a named standalone ability
// with no resource via auth.CheckNamed. Anonymous callers and missing named
// abilities return canonical unauthorized (401); authenticated callers denied
// by policy or missing an ability return canonical forbidden (403).
func CanNamed(ability string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c == nil || c.Request() == nil {
				return auth.ErrUnauthorized
			}

			if err := auth.CheckNamed(c.Request().Context(), ability); err != nil {
				return err
			}

			return next(c)
		}
	}
}

// Require returns Echo middleware that verifies the request context carries an
// authenticated auth.Principal, returning canonical unauthorized (401)
// otherwise. It never returns forbidden (403); authorization belongs to
// Can/CanNamed or controller checks.
func Require() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c == nil || c.Request() == nil {
				return auth.ErrUnauthorized
			}

			if err := auth.Require(c.Request().Context()); err != nil {
				return err
			}

			return next(c)
		}
	}
}

// ResourceFrom returns the resource loaded by Can middleware earlier in the
// request and whether it was present.
func ResourceFrom[T any](ctx context.Context) (*T, bool) {
	if ctx == nil {
		return nil, false
	}

	resource, ok := ctx.Value(loadedResourceKey[T]{}).(*T)
	if !ok || resource == nil {
		return nil, false
	}

	return resource, true
}
