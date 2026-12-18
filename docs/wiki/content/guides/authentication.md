---
title: Authorize requests with auth
summary: "Use hex/auth to model principals and typed users, implement user/password provider ports, define split collection/resource and named abilities, evaluate default-deny checks, and return canonical 401/403/404 decisions without a database."
aliases: [auth guide, authentication, authorization guide, authz guide, principal context, abilities guide]
tags: [guides, security]
owner: "@jordanbrauer"
verified_until: 2027-06-18
---

# Authorize requests with auth

`hex/auth` is the transport-free core for identity and authorization. This
guide builds principals and typed users, implements provider ports with fakes,
defines collection/resource/named abilities, and returns canonical 401/403
decisions with safe metadata. The complete API lives in [[Auth]]; error shapes
are in [[Errors]]. HTTP guards, sessions, basic/file providers, and middleware
wrap this core in adapter packages.

## Attach a principal and a typed user

`Principal` is the cheap framework identity; the application user is loaded
separately by a provider or guard. There is no `AuthRoles()` interface and no
global auth facade.

```go
func requestContext(ctx context.Context, user *domain.User) context.Context {
	principal := auth.NewPrincipal(
		user.ID,
		auth.KindUser,
		[]string{"editor"},
		map[string]any{"tenant": "acme"},
	)
	ctx = auth.WithPrincipal(ctx, principal)

	return auth.WithUser(ctx, user)
}
```

Read them back with `PrincipalFrom` and typed `User[T]`. Both helpers return
copies/pointers without reflection in application code:

```go
if err := auth.Require(ctx); err != nil {
	return err // canonical unauthorized (401)
}

principal, ok := auth.PrincipalFrom(ctx)
if !ok {
	return auth.ErrUnauthorized
}

user, ok := auth.User[domain.User](ctx)
if !ok {
	return auth.ErrUnauthorized
}
```

`auth.System()` and `auth.Anonymous()` are canonical principals for CLI/REPL
work and unauthenticated requests. They normally carry no app user, so
`User[T](ctx)` returns `false`; authorization still works from the principal.
Role and attribute helpers (`HasRole`, `HasAnyRole`, `HasAllRoles`,
`HasAttribute`, `Attribute`) inspect claims without a query.

## Implement provider ports

Providers map app data or identity-provider claims into `(*T, Principal)`.
Password-capable providers implement both ports; lookup-only providers only
need `FindByID`.

```go
type UserProvider[T any] interface {
	FindByID(ctx context.Context, id string) (*T, auth.Principal, error)
}

type PasswordProvider[T any] interface {
	Authenticate(ctx context.Context, identifier, password string) (*T, auth.Principal, error)
	SetPasswordHash(ctx context.Context, userID, hash string) error
}
```

```go
type userProvider struct {
	users map[string]*domain.User
}

func (p *userProvider) FindByID(ctx context.Context, id string) (*domain.User, auth.Principal, error) {
	if err := ctx.Err(); err != nil {
		return nil, auth.Principal{}, err
	}

	user, ok := p.users[id]
	if !ok {
		return nil, auth.Principal{}, errors.Unauthorized(errors.CodeUnauthorized, "invalid credentials")
	}

	return user, auth.NewUserPrincipal(user.ID, user.Roles, nil), nil
}

func (p *userProvider) Authenticate(ctx context.Context, identifier, password string) (*domain.User, auth.Principal, error) {
	// Verify the password with hex/hash through your adapter, then return
	// the user and principal. Return the same generic unauthorized error for
	// unknown accounts and wrong passwords.
	_ = identifier
	_ = password

	return nil, auth.Principal{}, errors.Unauthorized(errors.CodeUnauthorized, "invalid credentials")
}

func (p *userProvider) SetPasswordHash(ctx context.Context, userID, hash string) error {
	return nil // persist hash (already hashed by hex/hash)
}

var _ auth.UserProvider[domain.User] = (*userProvider)(nil)
var _ auth.PasswordProvider[domain.User] = (*userProvider)(nil)
```

`auth.Credentials{Identifier: ..., Password: ...}` is the transport-neutral
login value. Its formatting redacts the password. Do not reveal whether an
account exists; return canonical generic `unauthorized` for invalid credentials.

## Define collection and resource abilities

Build one immutable `Authorizer` with options and install it in context.
Collection abilities receive no resource; resource abilities receive the loaded
`*T` and are never called with nil.

```go
type Widget struct {
	ID      string
	OwnerID string
}

authorizer, err := auth.NewAuthorizer(
	auth.Define("reports.export", auth.AnyRole("admin")),
	auth.Collection[Widget](auth.CollectionAbilities[Widget]{
		auth.AbilityViewAny: auth.Allow(),                  // public list
		auth.AbilityCreate:  auth.Authenticated(),
		"publish":           auth.AnyRole("admin", "editor"),
		"tenantOnly":        auth.HasAttribute("tenant"),
	}),
	auth.Resource[Widget](auth.ResourceAbilities[Widget]{
		auth.AbilityView: auth.Authenticated(),
		auth.AbilityUpdate: func(ctx context.Context, p auth.Principal, w *Widget) error {
			if w.OwnerID != p.ID {
				return auth.Deny(auth.AbilityUpdate, w)
			}

			return nil
		},
		auth.AbilityDelete: auth.AnyRole("admin"),
	}),
)
if err != nil {
	return err
}

ctx = auth.WithAuthorizer(ctx, authorizer)
```

Named abilities (`auth.Define`) cover standalone actions. Missing abilities and
missing resource types deny by default whenever an `Authorizer` is installed;
checks without an installed authorizer also fail closed. Use `auth.Allow()` to
make a public action explicit.

Policy helpers available for collection and named actions:

| Helper | Allows when |
|---|---|
| `auth.AnyRole("admin", "editor")` | Authenticated and carries any listed role claim. |
| `auth.AllRoles("admin", "billing")` | Authenticated and carries all listed roles. |
| `auth.Authenticated()` | Any authenticated principal. |
| `auth.Allow()` | Every caller, including anonymous (public action). |
| `auth.HasAttribute("tenant")` | Authenticated and the claim exists. |
| `auth.AttributeEquals("region", "eu")` | Authenticated and the claim deep-equals the value. |

The helper inputs are copied when the policy is constructed. `NewAuthorizer`
also copies ability maps, so mutating maps after construction cannot change
the immutable registry; it is safe for concurrent request use. Duplicate or
invalid actions return `auth.invalid_policy`.

## Evaluate decisions and return 401/403

Use the typed helpers depending on what you have:

```go
// Collection action (no resource):
if err := auth.CheckCollection[Widget](ctx, auth.AbilityViewAny); err != nil {
	return err
}

// Resource action with a loaded instance:
widget := &Widget{ID: "w-1", OwnerID: "user-42"}
if err := auth.Check(ctx, auth.AbilityUpdate, widget); err != nil {
	return err
}

// Named standalone action:
if err := auth.CheckNamed(ctx, "reports.export"); err != nil {
	return err
}

// Boolean checks for views/conditional UI:
if auth.Allows(ctx, auth.AbilityUpdate, widget) {
	// render edit link
}
```

`auth.Can` is the route/controller-oriented alias of `Check`; `Require`
verifies authentication without transport concerns. Decisions are canonical:

- Missing or anonymous authentication → `unauthorized` (401).
- Authenticated but denied/missing ability → `forbidden` (403).
- Missing resource for a resource ability → `auth.nil_resource`
  (`invalid_argument`) without running a callback; adapters should not call
  resource checks until they have loaded the resource.

`auth.Deny(action, resource)` returns a canonical `forbidden` error with a
generic `forbidden` message and only safe attributes (`action`,
`resource_type`, and `resource_id` when available). Arbitrary policy errors are
canonicalized by the evaluator, so role lists, callback errors, and other
policy internals never leak into public responses.

## Load resources before ownership checks (404 before 403)

Load the resource before evaluating an instance ability so a missing record is
reported as not found and a denied existing record is forbidden:

```go
func updateWidget(ctx context.Context, widgets WidgetRepository, id string, input WidgetInput) error {
	widget, err := widgets.Get(ctx, id)
	if err != nil {
		return err // missing -> canonical not_found (404)
	}

	// Only after the resource exists do we check ownership/policy.
	if err := auth.Check(ctx, auth.AbilityUpdate, widget); err != nil {
		return err // denied -> canonical forbidden (403)
	}

	return widgets.Update(ctx, widget, input)
}
```

The same ordering applies to route guards: load first, then check the loaded
instance. The model dispatcher does not fetch resources for ownership policies;
it evaluates collection/metadata rules or calls an explicit check on an
already-loaded resource. Avoid checking the same action in both a route guard
and handler with different rules so decisions cannot contradict each other.

`hex/auth` does no HTTP work itself; guards and `Require`/`Can` HTTP middleware
adapters wrap these checks and `Require` with the shared error boundary. See
[[Session]], [[CSRF]], and [[HTTP server]] for the surrounding security stack.

## Test policies without a database

Construct fake principals, a fake provider, and a fresh `Authorizer` per test.
No database or global auth state is needed.

```go
func TestWidgetUpdateOwnership(t *testing.T) {
	authorizer, err := auth.NewAuthorizer(
		auth.Resource[Widget](auth.ResourceAbilities[Widget]{
			auth.AbilityUpdate: func(_ context.Context, p auth.Principal, w *Widget) error {
				if w.OwnerID != p.ID {
					return auth.Deny(auth.AbilityUpdate, w)
				}

				return nil
			},
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthorizer: %v", err)
	}

	ctx := auth.WithAuthorizer(context.Background(), authorizer)
	owner := auth.WithPrincipal(ctx, auth.NewUserPrincipal("u-1", nil, nil))
	other := auth.WithPrincipal(ctx, auth.NewUserPrincipal("u-2", nil, nil))
	widget := &Widget{ID: "w-1", OwnerID: "u-1"}

	if err := auth.Check(owner, auth.AbilityUpdate, widget); err != nil {
		t.Fatalf("owner update = %v, want nil", err)
	}

	if err := auth.Check(other, auth.AbilityUpdate, widget); errors.KindOf(err) != errors.KindForbidden {
		t.Fatalf("non-owner update kind = %v, want forbidden", errors.KindOf(err))
	}
}
```

Run tests with `-race`; the principal context helpers and immutable authorizer
are designed for concurrent reads.

## Security checklist

- Keep principals cheap: ID, kind, role claims, and non-secret attributes. Load
  application user records once through the provider.
- Use `auth.Require`/`auth.Check` core errors and canonical `Deny` metadata; do
  not leak policy reasons, roles, or resource fields in 403 payloads.
- Declare public actions explicitly with `auth.Allow()`; missing abilities deny.
- Load resources before ownership checks (404 before 403) and do not fetch
  resources inside the model dispatcher for ownership policy.
- Return generic invalid-credential errors from password providers; never log
  `auth.Credentials` password values.
- Never add a global mutable authorizer or `AuthRoles()` interface; install a
  built `Authorizer` in context and use provider role/attribute claims.
