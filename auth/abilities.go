package auth

import (
	"context"
	"reflect"

	"github.com/jordanbrauer/hex/errors"
)

// PolicyFunc evaluates an ability that has no resource, such as a collection
// action or a named ability. Return nil to allow; return an unauthorized error
// to require authentication or any other error to deny.
type PolicyFunc func(ctx context.Context, principal Principal) error

// ResourceFunc evaluates an ability for a loaded resource instance. The
// resource pointer is guaranteed non-nil by the evaluator.
type ResourceFunc[T any] func(ctx context.Context, principal Principal, resource *T) error

// CollectionAbilities maps collection action names to policies that receive no
// resource. Use the typed helpers AnyRole, AllRoles, Authenticated, Allow,
// HasAttribute, and AttributeEquals, or supply a PolicyFunc directly.
type CollectionAbilities[T any] map[string]PolicyFunc

// ResourceAbilities maps resource action names to policies that receive the
// loaded resource pointer. Use action names such as AbilityView,
// AbilityUpdate, AbilityDelete, or custom names; custom callbacks receive the
// typed *T and never a nil resource.
type ResourceAbilities[T any] map[string]ResourceFunc[T]

// Option configures an immutable Authorizer during NewAuthorizer.
type Option interface {
	apply(*authorizerConfig) error
}

type optionFunc func(*authorizerConfig) error

func (f optionFunc) apply(c *authorizerConfig) error {
	return f(c)
}

type collectionEntry struct {
	actions map[string]PolicyFunc
}

type resourceEntry struct {
	actions map[string]func(context.Context, Principal, any) error
}

type authorizerConfig struct {
	named       map[string]PolicyFunc
	collections map[reflect.Type]collectionEntry
	resources   map[reflect.Type]resourceEntry
}

// Authorizer is an immutable, concurrency-safe policy registry for one
// application or request context. Build it with NewAuthorizer and options;
// after construction its maps are read-only. Install it in context with
// WithAuthorizer and evaluate with Check, Allows, Can, CheckCollection, or
// CheckNamed. Missing abilities and missing resource types deny.
type Authorizer struct {
	named       map[string]PolicyFunc
	collections map[reflect.Type]collectionEntry
	resources   map[reflect.Type]resourceEntry
}

// NewAuthorizer builds an immutable Authorizer from ability definitions.
// Options are applied once in order; invalid actions, nil callbacks, or
// duplicate action names return ErrInvalidPolicy. An Authorizer with no
// abilities denies every request by default.
func NewAuthorizer(options ...Option) (*Authorizer, error) {
	config := authorizerConfig{
		named:       make(map[string]PolicyFunc),
		collections: make(map[reflect.Type]collectionEntry),
		resources:   make(map[reflect.Type]resourceEntry),
	}

	for _, option := range options {
		if option == nil {
			continue
		}

		if err := option.apply(&config); err != nil {
			return nil, err
		}
	}

	return &Authorizer{
		named:       config.named,
		collections: config.collections,
		resources:   config.resources,
	}, nil
}

// Define declares a named ability for standalone actions such as
// "reports.export". Named abilities are evaluated with CheckNamed or
// AllowsNamed and do not receive a resource.
func Define(action string, policy PolicyFunc) Option {
	return optionFunc(func(c *authorizerConfig) error {
		if action == "" || policy == nil {
			return ErrInvalidPolicy.With("kind", "named", AttrAction, action)
		}

		if _, exists := c.named[action]; exists {
			return ErrInvalidPolicy.With("kind", "named", AttrAction, action, "reason", "duplicate")
		}

		c.named[action] = policy

		return nil
	})
}

// Collection registers collection abilities for type T (for example viewAny
// and create). Collections receive no resource. Multiple Collection options
// for the same T are merged; duplicate action names return ErrInvalidPolicy.
func Collection[T any](abilities CollectionAbilities[T]) Option {
	return optionFunc(func(c *authorizerConfig) error {
		key := reflect.TypeFor[T]()
		entry := c.collections[key]

		if entry.actions == nil {
			entry.actions = make(map[string]PolicyFunc, len(abilities))
		}

		for action, policy := range abilities {
			if action == "" || policy == nil {
				return ErrInvalidPolicy.With("kind", "collection", AttrAction, action, AttrResourceType, typeNameForType(key))
			}

			if _, exists := entry.actions[action]; exists {
				return ErrInvalidPolicy.With("kind", "collection", AttrAction, action, AttrResourceType, typeNameForType(key), "reason", "duplicate")
			}

			entry.actions[action] = policy
		}

		c.collections[key] = entry

		return nil
	})
}

// Resource registers instance abilities for type T (for example view, update,
// delete, or custom actions). Callbacks receive the loaded *T and are never
// invoked with a nil resource. Multiple Resource options for the same T are
// merged; duplicate action names return ErrInvalidPolicy.
func Resource[T any](abilities ResourceAbilities[T]) Option {
	return optionFunc(func(c *authorizerConfig) error {
		key := reflect.TypeFor[T]()
		entry := c.resources[key]

		if entry.actions == nil {
			entry.actions = make(map[string]func(context.Context, Principal, any) error, len(abilities))
		}

		for action, policy := range abilities {
			if action == "" || policy == nil {
				return ErrInvalidPolicy.With("kind", "resource", AttrAction, action, AttrResourceType, typeNameForType(key))
			}

			if _, exists := entry.actions[action]; exists {
				return ErrInvalidPolicy.With("kind", "resource", AttrAction, action, AttrResourceType, typeNameForType(key), "reason", "duplicate")
			}

			callback := policy
			entry.actions[action] = func(ctx context.Context, principal Principal, resource any) error {
				typed, ok := resource.(*T)
				if !ok || typed == nil {
					return ErrNilResource.With(AttrAction, action)
				}

				return callback(ctx, principal, typed)
			}
		}

		c.resources[key] = entry

		return nil
	})
}

// AnyRole allows an authenticated principal carrying at least one of the
// supplied roles. Anonymous principals yield unauthorized; authenticated
// principals without a matching role yield forbidden.
func AnyRole(roles ...string) PolicyFunc {
	copied := cloneStrings(roles)

	return func(_ context.Context, principal Principal) error {
		if !principal.IsAuthenticated() {
			return ErrUnauthorized
		}

		if principal.HasAnyRole(copied...) {
			return nil
		}

		return ErrForbidden
	}
}

// AllRoles allows an authenticated principal carrying every supplied role. At
// least one role must be supplied. Anonymous principals yield unauthorized;
// authenticated principals missing a role yield forbidden.
func AllRoles(roles ...string) PolicyFunc {
	copied := cloneStrings(roles)

	return func(_ context.Context, principal Principal) error {
		if !principal.IsAuthenticated() {
			return ErrUnauthorized
		}

		if len(copied) == 0 || !principal.HasAllRoles(copied...) {
			return ErrForbidden
		}

		return nil
	}
}

// Authenticated allows any authenticated principal and rejects missing or
// anonymous authentication with unauthorized.
func Authenticated() PolicyFunc {
	return func(_ context.Context, principal Principal) error {
		if !principal.IsAuthenticated() {
			return ErrUnauthorized
		}

		return nil
	}
}

// Allow allows every caller, including anonymous requests. Use it for public
// collection actions where an ability entry is still required to document the
// action explicitly.
func Allow() PolicyFunc {
	return func(context.Context, Principal) error {
		return nil
	}
}

// HasAttribute allows an authenticated principal carrying a claim with the
// supplied key. Missing authentication yields unauthorized; a missing claim
// yields forbidden.
func HasAttribute(key string) PolicyFunc {
	return func(_ context.Context, principal Principal) error {
		if !principal.IsAuthenticated() {
			return ErrUnauthorized
		}

		if !principal.HasAttribute(key) {
			return ErrForbidden
		}

		return nil
	}
}

// AttributeEquals allows an authenticated principal whose named claim equals
// want. The comparison uses reflect.DeepEqual against a copied value. Missing
// authentication yields unauthorized; a missing or different claim yields
// forbidden.
func AttributeEquals(key string, want any) PolicyFunc {
	expected := cloneValue(want)

	return func(_ context.Context, principal Principal) error {
		if !principal.IsAuthenticated() {
			return ErrUnauthorized
		}

		value, ok := principal.Attribute(key)
		if !ok || !reflect.DeepEqual(value, expected) {
			return ErrForbidden
		}

		return nil
	}
}

// Deny returns a canonical forbidden error for action and resource. The error
// has code "forbidden", kind forbidden, a generic public message, and only
// safe attributes: action, resource_type, and resource_id when applicable. It
// never includes policy internals, callback errors, roles, or resource fields
// beyond the identifier.
func Deny(action string, resource any) *errors.Error {
	attrs := []any{AttrAction, action}

	if typeName, id, ok := resourceInfo(resource); ok {
		if typeName != "" {
			attrs = append(attrs, AttrResourceType, typeName)
		}

		if id != "" {
			attrs = append(attrs, AttrResourceID, id)
		}
	}

	return ErrForbidden.With(attrs...)
}

// Check evaluates a resource ability for resource and returns nil when
// allowed, canonical unauthorized (401) when authentication is missing or
// anonymous, and canonical forbidden (403) when authenticated but denied. A
// nil resource returns ErrNilResource without invoking any callback.
func Check[T any](ctx context.Context, action string, resource *T) error {
	return checkResource(ctx, action, resource)
}

// Can is the route/controller-oriented alias for Check. It returns the same
// nil/unauthorized/forbidden decisions and never touches transport packages.
func Can[T any](ctx context.Context, action string, resource *T) error {
	return checkResource(ctx, action, resource)
}

// Allows reports whether a resource ability is allowed. It is shorthand for
// Check() == nil and is intended for conditional UI and rendering decisions.
func Allows[T any](ctx context.Context, action string, resource *T) bool {
	return checkResource(ctx, action, resource) == nil
}

// HasCollectionAbility reports whether a declares a collection ability named
// action for T. It is read-only introspection for adapters that need to detect
// missing abilities before evaluating a policy.
func HasCollectionAbility[T any](a *Authorizer, action string) bool {
	if a == nil || action == "" {
		return false
	}

	entry, ok := a.collections[reflect.TypeFor[T]()]
	if !ok {
		return false
	}

	_, ok = entry.actions[action]

	return ok
}

// HasResourceAbility reports whether a declares a resource ability named
// action for T. It is read-only introspection for adapters that must deny a
// missing ability without loading a resource or invoking a nil-resource
// callback.
func HasResourceAbility[T any](a *Authorizer, action string) bool {
	if a == nil || action == "" {
		return false
	}

	entry, ok := a.resources[reflect.TypeFor[T]()]
	if !ok {
		return false
	}

	_, ok = entry.actions[action]

	return ok
}

// HasNamedAbility reports whether a declares a named ability called action.
func HasNamedAbility(a *Authorizer, action string) bool {
	if a == nil || action == "" {
		return false
	}

	_, ok := a.named[action]

	return ok
}

// CheckCollection evaluates a collection ability for type T (for example
// viewAny or create) and returns nil, canonical unauthorized, or canonical
// forbidden. Collection policies receive no resource.
func CheckCollection[T any](ctx context.Context, action string) error {
	principal, present := PrincipalFrom(ctx)
	if !present {
		principal = Anonymous()
	}

	authenticated := present && principal.IsAuthenticated()

	authorizer, _ := AuthorizerFrom(ctx)
	if authorizer == nil {
		return denyOrUnauthorized(authenticated, action, nil)
	}

	entry, ok := authorizer.collections[reflect.TypeFor[T]()]
	if !ok {
		return denyOrUnauthorized(authenticated, action, nil)
	}

	policy, ok := entry.actions[action]
	if !ok {
		return denyOrUnauthorized(authenticated, action, nil)
	}

	return normalizePolicyError(authenticated, action, nil, policy(ctx, principal))
}

// AllowsCollection reports whether a collection ability is allowed for type T.
func AllowsCollection[T any](ctx context.Context, action string) bool {
	return CheckCollection[T](ctx, action) == nil
}

// CheckNamed evaluates a named ability (for example reports.export) and
// returns nil, canonical unauthorized, or canonical forbidden. Missing named
// abilities deny when an Authorizer is installed.
func CheckNamed(ctx context.Context, action string) error {
	principal, present := PrincipalFrom(ctx)
	if !present {
		principal = Anonymous()
	}

	authenticated := present && principal.IsAuthenticated()

	authorizer, _ := AuthorizerFrom(ctx)
	if authorizer == nil {
		return denyOrUnauthorized(authenticated, action, nil)
	}

	policy, ok := authorizer.named[action]
	if !ok {
		return denyOrUnauthorized(authenticated, action, nil)
	}

	return normalizePolicyError(authenticated, action, nil, policy(ctx, principal))
}

// AllowsNamed reports whether a named ability is allowed.
func AllowsNamed(ctx context.Context, action string) bool {
	return CheckNamed(ctx, action) == nil
}

// Require verifies that ctx carries an authenticated Principal and returns
// canonical unauthorized otherwise. It is the transport-free core of
// authentication middleware; HTTP adapters wrap it with their response writer.
func Require(ctx context.Context) error {
	principal, ok := PrincipalFrom(ctx)
	if !ok || !principal.IsAuthenticated() {
		return ErrUnauthorized
	}

	return nil
}

func checkResource[T any](ctx context.Context, action string, resource *T) error {
	if resource == nil {
		return ErrNilResource.With(AttrAction, action, AttrResourceType, typeNameForType(reflect.TypeFor[T]()))
	}

	principal, present := PrincipalFrom(ctx)
	if !present {
		principal = Anonymous()
	}

	authenticated := present && principal.IsAuthenticated()

	authorizer, _ := AuthorizerFrom(ctx)
	if authorizer == nil {
		return denyOrUnauthorized(authenticated, action, resource)
	}

	entry, ok := authorizer.resources[reflect.TypeFor[T]()]
	if !ok {
		return denyOrUnauthorized(authenticated, action, resource)
	}

	callback, ok := entry.actions[action]
	if !ok {
		return denyOrUnauthorized(authenticated, action, resource)
	}

	return normalizePolicyError(authenticated, action, resource, callback(ctx, principal, resource))
}

func denyOrUnauthorized(authenticated bool, action string, resource any) error {
	if !authenticated {
		return ErrUnauthorized
	}

	return Deny(action, resource)
}

func normalizePolicyError(authenticated bool, action string, resource any, err error) error {
	if err == nil {
		return nil
	}

	if errors.KindOf(err) == errors.KindUnauthorized {
		return ErrUnauthorized
	}

	if !authenticated {
		return ErrUnauthorized
	}

	return Deny(action, resource)
}
