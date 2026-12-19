package auth

import (
	"context"
	"reflect"
)

type principalKey struct{}

type authorizerKey struct{}

type userKey struct {
	typ reflect.Type
}

// WithPrincipal returns a context carrying a defensive copy of p. Mutating p
// or its roles/attributes after this call does not change the stored
// principal, and the parent context is unchanged.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p.Clone())
}

// PrincipalFrom returns a defensive copy of the principal stored by
// WithPrincipal and whether one was present. The boolean is true even when the
// stored principal is anonymous; use Principal.IsAuthenticated or Require to
// distinguish an authenticated identity.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	if ctx == nil {
		return Principal{}, false
	}

	p, ok := ctx.Value(principalKey{}).(Principal)
	if !ok {
		return Principal{}, false
	}

	return p.Clone(), true
}

// WithAuthorizer returns a context carrying a. Installing an Authorizer opts
// the request/context into authorization; once installed, Check, Allows, Can,
// CheckCollection, and CheckNamed evaluate against it and deny when an ability
// or resource type is missing. Passing nil leaves ctx unchanged.
func WithAuthorizer(ctx context.Context, a *Authorizer) context.Context {
	if a == nil {
		return ctx
	}

	return context.WithValue(ctx, authorizerKey{}, a)
}

// AuthorizerFrom returns the Authorizer stored by WithAuthorizer and whether
// one was present.
func AuthorizerFrom(ctx context.Context) (*Authorizer, bool) {
	if ctx == nil {
		return nil, false
	}

	a, ok := ctx.Value(authorizerKey{}).(*Authorizer)
	if !ok || a == nil {
		return nil, false
	}

	return a, true
}

// WithUser returns a context carrying the application's typed user loaded by a
// guard or provider. Different T types are stored independently, so a context
// can carry only the exact application user type requested with User[T].
// System and anonymous principals normally have no application user.
func WithUser[T any](ctx context.Context, user *T) context.Context {
	return context.WithValue(ctx, userKey{typ: reflect.TypeFor[T]()}, user)
}

// User returns the application user of type T stored by WithUser and whether
// one was present. Storing a nil pointer with WithUser clears the typed user
// for that context. It is transport-free and requires no reflection in caller
// code or global facade; the guard/provider owns loading and context binding.
func User[T any](ctx context.Context) (*T, bool) {
	if ctx == nil {
		return nil, false
	}

	user, ok := ctx.Value(userKey{typ: reflect.TypeFor[T]()}).(*T)
	if !ok || user == nil {
		return nil, false
	}

	return user, true
}
