// Package auth provides transport-free authentication and authorization
// primitives for hex applications.
//
// The package splits identity into two layers. Principal is the framework's
// immutable request identity (ID, kind, roles, attributes) carried in context
// for policies, audit logs, and error reports. The application's typed user
// record is loaded separately by a user provider and made available through
// User[T](ctx). Providers map application records or identity-provider claims
// into (*T, Principal), so application code never implements framework-owned
// user methods such as AuthRoles.
//
// Authorization is typed Go policy, not resource strings or an HRN registry.
// CollectionAbilities[T] cover actions with no resource (viewAny, create) and
// ResourceAbilities[T] cover instance actions (view, update, delete, custom)
// whose callback receives the loaded *T. Named abilities cover standalone
// actions such as reports.export. Build an immutable Authorizer once with
// NewAuthorizer and Define, Collection, and Resource options, install it in
// context with WithAuthorizer, and evaluate decisions with Check, Allows, Can,
// CheckCollection, or CheckNamed. Missing abilities deny when an Authorizer is
// installed. Policies never receive a nil resource.
//
// Missing or anonymous authentication yields the canonical unauthorized error
// (401); an authenticated principal denied by policy yields forbidden (403)
// with only safe action/resource-type/resource-ID attributes. Checks fail
// closed when no Authorizer is installed: missing abilities, resource types,
// or a missing Authorizer all deny. Load resources in
// controllers or route guards before checking instance abilities so a missing
// record remains 404 while a denied ownership check is 403.
//
// Provider ports are small: UserProvider[T] supplies FindByID and
// PasswordProvider[T] adds Authenticate and SetPasswordHash. Guards, session
// and HTTP middleware, file/basic providers, and config/lifecycle wiring live
// in adapter subpackages added separately. This core imports only the standard
// library and hex/errors; it knows nothing about HTTP, sessions, models, Lua,
// providers, configuration, or logging.
//
// Example:
//
//	principal := auth.NewPrincipal("user-42", auth.KindUser, []string{"editor"}, nil)
//	ctx := auth.WithPrincipal(context.Background(), principal)
//	ctx = auth.WithUser(ctx, &User{ID: "user-42"})
//
//	authorizer, err := auth.NewAuthorizer(
//		auth.Define("reports.export", auth.AnyRole("admin")),
//		auth.Collection[Widget](auth.CollectionAbilities[Widget]{
//			auth.AbilityViewAny: auth.Authenticated(),
//			auth.AbilityCreate:  auth.AnyRole("admin", "editor"),
//		}),
//		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
//			auth.AbilityUpdate: func(ctx context.Context, p auth.Principal, w *Widget) error {
//				if w.OwnerID != p.ID {
//					return auth.Deny(auth.AbilityUpdate, w)
//				}
//				return nil
//			},
//		}),
//	)
//	if err != nil {
//		return err
//	}
//	ctx = auth.WithAuthorizer(ctx, authorizer)
//
//	if err := auth.CheckCollection[Widget](ctx, auth.AbilityViewAny); err != nil {
//		return err
//	}
package auth

import "github.com/jordanbrauer/hex/errors"

// Canonical ability names for the default collection and resource actions.
// Applications may define custom action names in CollectionAbilities,
// ResourceAbilities, or named abilities; these constants cover the common CRUD
// vocabulary shared with hex/model action conventions.
const (
	// AbilityViewAny is the collection action for listing or viewing a set.
	AbilityViewAny = "viewAny"
	// AbilityCreate is the collection action for creating a new resource.
	AbilityCreate = "create"
	// AbilityView is the resource action for viewing one instance.
	AbilityView = "view"
	// AbilityUpdate is the resource action for changing one instance.
	AbilityUpdate = "update"
	// AbilityDelete is the resource action for removing one instance.
	AbilityDelete = "delete"
)

// Safe attribute keys attached to canonical forbidden errors. Deny never
// includes policy names, roles, callback errors, or other policy internals.
const (
	// AttrAction names the ability or action that was denied.
	AttrAction = "action"
	// AttrResourceType names the Go type of the denied resource when present.
	AttrResourceType = "resource_type"
	// AttrResourceID names the resource identifier when one can be determined.
	AttrResourceID = "resource_id"
)

// Canonical auth errors. Messages are intentionally generic and safe to
// surface; no error carries credentials, policy internals, or resource
// contents.
var (
	// ErrUnauthorized means authentication is missing, anonymous, or invalid.
	// Its canonical code is "unauthorized" and its kind is unauthorized (401).
	ErrUnauthorized = errors.Unauthorized(errors.CodeUnauthorized, "authentication required")

	// ErrInvalidCredentials is the generic canonical failure for invalid login
	// credentials. Its code is "unauthorized" and its kind is unauthorized
	// (401); guards and password providers return it without revealing whether
	// the account exists.
	ErrInvalidCredentials = errors.Unauthorized(errors.CodeUnauthorized, "invalid credentials")

	// ErrForbidden is the base canonical denial error. Its canonical code is
	// "forbidden" and its kind is forbidden (403). Deny returns a copy with
	// safe action and resource attributes.
	ErrForbidden = errors.Forbidden(errors.CodeForbidden, "forbidden")

	// ErrInvalidPolicy means an Authorizer option or ability definition is
	// invalid, such as an empty action, a nil callback, or a duplicate action.
	ErrInvalidPolicy = errors.Invalid("auth.invalid_policy", "invalid authorization policy")

	// ErrNilResource means a resource ability was evaluated with a nil
	// resource. Resource callbacks are never invoked with nil.
	ErrNilResource = errors.Invalid("auth.nil_resource", "resource is required for this ability")
)
