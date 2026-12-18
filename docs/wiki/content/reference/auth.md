---
title: Auth
summary: "Transport-free authentication and authorization core: immutable Principal and context helpers, typed user retrieval, UserProvider/PasswordProvider ports, split collection/resource abilities, named abilities, default-deny Authorizer evaluation, canonical 401/403 checks, and safe Deny metadata."
aliases: [auth, hex/auth, principal, principal kind, user provider, password provider, collection abilities, resource abilities, named abilities, authorizer, authorization, authz, deny, forbidden, unauthorized]
tags: [reference, security]
verified_until: 2027-06-18
infobox:
  package: "`hex/auth`"
  subpackages: "guards, session/basic/file providers, and HTTP middleware are separate adapter packages"
  related: "[[Session]], [[CSRF]], [[Errors]], [[HTTP server]], [[Authorize requests with auth]]"
---

# Auth

`hex/auth` is the transport-free authentication and authorization core. It
defines the framework `Principal` carried in context, typed application-user
context storage, small provider ports for app-owned users, and typed Go
authorization policies. Guards, session/basic/file providers, and HTTP
middleware wrap this core in separate adapter packages.

The core imports only the standard library and `hex/errors`. It does not import
Echo/`hex/web`, `hex/session`, `hex/model`, `hex/lua`, providers,
configuration, or logging. Authorization is typed Go policy — there is no HRN,
resource registry, resolver, or global mutable auth facade, and application
users do not implement a framework `AuthRoles()` method.

## When to use it

- Attach a cheap request identity (`Principal`) for policies, audit, and
  correlation, while loading the application's typed user record separately.
- Implement `UserProvider[T]` (and `PasswordProvider[T]` when passwords are
  verified) over an existing database, API, or identity provider.
- Declare collection, resource, and named abilities for typed Go checks in
  handlers, controllers, dispatchers, and views.
- Return canonical 401/403 errors with safe metadata and no policy internals.
- Test policies and providers without a database using fake principals and
  providers.

Do not use `hex/auth` to render responses or read cookies (that is an HTTP
adapter), to store users or roles (apps own their users; roles are claims), or
as a Casbin replacement (`hex/policy` remains the optional dynamic RBAC layer).

## Two identity layers

| Layer | Type | Purpose |
|---|---|---|
| Framework principal | `auth.Principal` | Always cheap: ID, kind, role claims, attributes. Flows through policies, logs, audit, and errors without a query. |
| Application user | `*T` via `auth.User[T](ctx)` | The app's typed record loaded once by a guard/provider. No framework user interface or `AuthRoles()` method. |

`Principal` is immutable by convention: construct it with `NewPrincipal`,
`NewUserPrincipal`, `NewServicePrincipal`, `System`, or `Anonymous`, and treat
it as read-only after storing it in context. Constructors and context helpers
defensively copy `Roles` and `Attributes` (including nested
`map[string]any`/slice values), and `PrincipalFrom` returns a copy, so one
request cannot mutate another's claims.

Kinds are `KindUser`, `KindService`, `KindSystem`, and `KindAnonymous`. A
principal `IsAuthenticated` when its kind is user, service, or system and it has
a non-empty ID. `System()` is the canonical `system`/`KindSystem` principal used
by CLI/REPL/framework work; `Anonymous()` has an empty ID and `KindAnonymous`.
System and anonymous principals normally have no application user, so
`User[T](ctx)` returns `false`.

```go
principal := auth.NewPrincipal("user-42", auth.KindUser, []string{"editor"}, map[string]any{
	"tenant": "acme",
	"region": "eu",
})
ctx := auth.WithPrincipal(context.Background(), principal)
ctx = auth.WithUser(ctx, &domain.User{ID: "user-42"})

user, ok := auth.User[domain.User](ctx)
```

## Principal context and helpers

| Symbol | Signature | Notes |
|---|---|---|
| `WithPrincipal` | `func WithPrincipal(ctx context.Context, p Principal) context.Context` | Stores a defensive copy; parent context unchanged. |
| `PrincipalFrom` | `func PrincipalFrom(ctx context.Context) (Principal, bool)` | Returns a copy and whether one was stored. Anonymous is present but unauthenticated. |
| `WithUser` | `func WithUser[T any](ctx context.Context, user *T) context.Context` | Stores an application user under its exact Go type. |
| `User` | `func User[T any](ctx context.Context) (*T, bool)` | Retrieves the typed user; different `T` types are isolated. |
| `WithAuthorizer` | `func WithAuthorizer(ctx context.Context, a *Authorizer) context.Context` | Installs the immutable policy registry for checks in this context. |
| `AuthorizerFrom` | `func AuthorizerFrom(ctx context.Context) (*Authorizer, bool)` | Returns the installed authorizer. |
| `Require` | `func Require(ctx context.Context) error` | Returns canonical `unauthorized` unless an authenticated principal is present. |

## Provider ports

```go
type UserProvider[T any] interface {
	FindByID(ctx context.Context, id string) (*T, Principal, error)
}

type PasswordProvider[T any] interface {
	Authenticate(ctx context.Context, identifier, password string) (*T, Principal, error)
	SetPasswordHash(ctx context.Context, userID, hash string) error
}
```

- Password-capable providers implement both `UserProvider[T]` and
  `PasswordProvider[T]`. `SetPasswordHash` receives a hash from `hex/hash`, never
  a plaintext password.
- JWT/API-key/OAuth providers need only `UserProvider[T]`; there are no dummy
  password methods to implement.
- Providers map app records/claims into `(*T, Principal)` and should return a
  generic canonical `unauthorized` for invalid credentials so account
  existence is not revealed.
- `Credentials` is the transport-neutral `{Identifier, Password}` value passed
  to login helpers. Its `String`, `GoString`, `Format`, and `MarshalJSON`
  methods redact the password so logs and diagnostics never serialize it.

## Typed authorization

Authorization splits by whether the action operates on a resource:

| Ability set | Type | Callback | Typical actions |
|---|---|---|---|
| Collection | `CollectionAbilities[T] map[string]PolicyFunc` | `func(ctx, Principal) error` — no resource | `viewAny`, `create`, custom collection actions |
| Resource | `ResourceAbilities[T] map[string]ResourceFunc[T]` | `func(ctx, Principal, *T) error` — loaded instance | `view`, `update`, `delete`, custom instance actions |
| Named | `auth.Define(name, PolicyFunc)` | `func(ctx, Principal) error` — standalone | `reports.export`, other non-resource actions |

Resource callbacks are never invoked with a nil resource. Evaluating a resource
ability with a nil `*T` returns `auth.nil_resource` (`invalid_argument`). Use
custom action names freely; `AbilityViewAny`, `AbilityCreate`, `AbilityView`,
`AbilityUpdate`, and `AbilityDelete` are provided constants for the common
vocabulary. Model action mapping (`index→viewAny`, `show→view`, `store→create`,
`update→update`, `destroy→delete`) belongs to the model integration adapter.

### Authorizer

`Authorizer` is an immutable, concurrency-safe policy registry built once with
`NewAuthorizer`. Its options copy input maps and validate definitions; invalid
or duplicate actions return `auth.invalid_policy`. Install it with
`WithAuthorizer`; requests only read from it.

```go
authorizer, err := auth.NewAuthorizer(
	auth.Define("reports.export", auth.AnyRole("admin")),
	auth.Collection[Widget](auth.CollectionAbilities[Widget]{
		auth.AbilityViewAny: auth.Allow(),
		auth.AbilityCreate:  auth.Authenticated(),
		"publish":           auth.AnyRole("admin", "editor"),
	}),
	auth.Resource[Widget](auth.ResourceAbilities[Widget]{
		auth.AbilityView: auth.Authenticated(),
		auth.AbilityUpdate: func(ctx context.Context, p auth.Principal, w *Widget) error {
			if w.OwnerID != p.ID {
				return auth.Deny(auth.AbilityUpdate, w)
			}

			return nil
		},
	}),
)
if err != nil {
	return err
}

ctx = auth.WithAuthorizer(ctx, authorizer)
```

Missing abilities and missing resource types **deny** whenever an `Authorizer`
is installed. Checks also fail closed when no `Authorizer` is installed in the
context, so a composition that forgets to install one cannot accidentally allow
access.

### Policy helpers

| Helper | Signature / result | Semantics |
|---|---|---|
| `AnyRole` | `func AnyRole(roles ...string) PolicyFunc` | Requires authentication; allows any matching role claim; otherwise denies. |
| `AllRoles` | `func AllRoles(roles ...string) PolicyFunc` | Requires authentication and at least one role; all must be present. |
| `Authenticated` | `func Authenticated() PolicyFunc` | Allows any authenticated principal. |
| `Allow` | `func Allow() PolicyFunc` | Public action: allows every caller, including anonymous. |
| `HasAttribute` | `func HasAttribute(key string) PolicyFunc` | Requires authentication and a present attribute key. |
| `AttributeEquals` | `func AttributeEquals(key string, want any) PolicyFunc` | Requires authentication and a claim equal to `want` (deep equality). |

`Principal` also exposes role/attribute helpers: `HasRole`, `HasAnyRole`,
`HasAllRoles`, `HasAttribute`, and `Attribute` (which returns a copied value).
The supplied role helpers copy their role slice so later caller mutation cannot
change the policy.

### Check, Allows, Can, and Require

| Helper | Signature | Result |
|---|---|---|
| `Check` | `func Check[T any](ctx, action string, resource *T) error` | nil, canonical 401 `unauthorized`, or canonical 403 `forbidden`. |
| `Can` | `func Can[T any](ctx, action string, resource *T) error` | Route/controller-oriented alias of `Check` with the same decisions. |
| `Allows` | `func Allows[T any](ctx, action string, resource *T) bool` | `Check(...) == nil` for conditional UI. |
| `CheckCollection` | `func CheckCollection[T any](ctx, action string) error` | Evaluates a collection ability for type `T` with no resource. |
| `AllowsCollection` | `func AllowsCollection[T any](ctx, action string) bool` | Boolean collection check. |
| `CheckNamed` | `func CheckNamed(ctx, action string) error` | Evaluates a named ability. |
| `AllowsNamed` | `func AllowsNamed(ctx, action string) bool` | Boolean named check. |
| `Require` | `func Require(ctx) error` | Canonical `unauthorized` unless authenticated. |

### 401 vs 403, 404-before-403, and default deny

- **401 `unauthorized`**: authentication is missing, anonymous, or a policy
  requires authentication. Any policy denial for an unauthenticated caller is
  normalized to `unauthorized`.
- **403 `forbidden`**: the caller is authenticated but the policy, missing
  ability, or missing resource type denied the action.
- **404 before 403**: resource-loading controllers and route guards must load
  the model/resource first, returning `not_found` (404) when it does not exist,
  and only then evaluate ownership/resource abilities. The model dispatcher must
  not fetch resources for ownership policy; it checks collection/metadata rules
  or invokes an explicit check on an already-loaded resource. This keeps
  non-existent resources indistinguishable from inaccessible ones where required
  and prevents double or contradictory decisions.
- **Default deny**: an installed `Authorizer` denies actions or resource types
  it has no ability for. Declare public actions explicitly with `Allow()`.

### Deny and error safety

`Deny(action, resource)` returns a fresh canonical `forbidden` error with a
generic `forbidden` public message and only safe attributes:

| Attribute | Key | When |
|---|---|---|
| Action | `action` | Always (availability/action name). |
| Resource type | `resource_type` | When a non-nil resource type is available (for example `Widget`). |
| Resource ID | `resource_id` | When a string/ID field/`ID() string` method yields one. |

`Deny` never includes policy callback errors, role lists, principal
attributes, resource fields other than the ID, or other policy internals.
Evaluator checks canonicalize arbitrary policy failures the same way: an
`unauthorized`-kind policy result becomes canonical unauthorized, and any other
non-nil policy error becomes canonical forbidden with safe metadata. Local
policy errors are not attached to the public error.

## Errors

| Error | Code | Kind | When |
|---|---|---|---|
| `ErrUnauthorized` | `unauthorized` | `unauthorized` | Missing/anonymous authentication or auth-required policy denial (401). |
| `ErrForbidden` / `Deny` | `forbidden` | `forbidden` | Authenticated denial, missing ability/type, or explicit `Deny` (403). |
| `ErrInvalidPolicy` | `auth.invalid_policy` | `invalid_argument` | Empty action, nil callback, or duplicate ability in `NewAuthorizer`. |
| `ErrNilResource` | `auth.nil_resource` | `invalid_argument` | Resource ability evaluated with a nil `*T`; no callback runs. |

See [[Errors]] for envelopes, reporting, and HTTP status mapping.

## Security notes

- Keep `Principal.Attributes` to cheap, non-secret identity claims; policies
  receive the principal and loaded resource pointer, not the application user
  type. Policies needing repository data capture it explicitly.
- Never place passwords, session IDs, or raw tokens in `Principal.Attributes`,
  policy errors, or `Deny` resources; `Deny` only extracts an ID.
- Load resources before ownership checks (404 before 403) and avoid checking the
  same ability twice in both a route guard and a handler with different rules.
- `Authorizer` is immutable after `NewAuthorizer`; do not add a global mutable
  facade. Install one authorizer per application context/request and reuse it
  concurrently.
- There is no `AuthRoles()` interface, HRN parser, resource registry, resolver,
  or mandatory role table. Optional dynamic RBAC/Casbin belongs to a separate
  package over `hex/policy`.
- Use `Require`/`Check` core errors and let the shared HTTP boundary map 401/403;
  auth middleware adapters do not invent new error shapes.

Related: [[Authorize requests with auth]], [[Session]], [[CSRF]],
[[HTTP server]], [[Errors]].
