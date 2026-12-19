---
title: Auth
summary: "Authentication and authorization for hex: the transport-free core (Principal, typed users, provider ports, typed abilities) plus session/basic guards, htpasswd file provider, default login throttle, HTTP middleware, and auth config/provider wiring."
aliases: [auth, hex/auth, hex/auth/http, hex/auth/basic, hex/auth/file, hex/auth/provider, hex/auth/rbac, hex/auth/rbac/provider, rbac, principal, principal kind, user provider, password provider, collection abilities, resource abilities, named abilities, authorizer, authorization, authz, deny, forbidden, unauthorized, session guard, basic auth, htpasswd, login throttle]
tags: [reference, security]
verified_until: 2027-06-18
infobox:
  package: "`hex/auth`"
  subpackages: "`hex/auth/http`, `hex/auth/basic`, `hex/auth/file`, `hex/auth/provider`, `hex/auth/rbac`, `hex/auth/rbac/provider`"
  config: "`auth.*`, `HEX_AUTH_*` ([[Configuration]])"
  related: "[[Session]], [[CSRF]], [[Errors]], [[HTTP server]], [[Authorize requests with auth]]"
---

# Auth

`hex/auth` is the transport-free authentication and authorization core. It
defines the framework `Principal` carried in context, typed application-user
context storage, small provider ports for app-owned users, and typed Go
authorization policies. Guards and adapters wrap this core in separate
packages: `hex/auth/http` (session guard, Attempt/Login/Logout, `Require`/
`Optional` middleware, route `Can`/`CanNamed`/`Require` authorization helpers,
login throttle), `hex/auth/basic` (HTTP Basic), `hex/auth/file` (htpasswd
provider), `hex/auth/provider` (config/lifecycle wiring), `hex/auth/rbac`
(optional managed RBAC over `hex/policy`), and `hex/auth/rbac/provider`
(lifecycle/config/auth integration for managed RBAC). The package-only
`hex/model/authz` adapter wires typed abilities into model actions and the
dispatcher policy seam; see [[Model authorization]].

The core imports only the standard library and `hex/errors`. It does not import
Echo/`hex/web`, `hex/session`, `hex/ratelimit`, `hex/model`, `hex/lua`,
providers, configuration, or logging. Authorization is typed Go policy — there
is no HRN, resource registry, resolver, or global mutable auth facade, and
application users do not implement a framework `AuthRoles()` method.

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
adapter), to store users (apps own their users), or as a Casbin replacement
(`hex/policy` remains the Casbin wrapper; `hex/auth/rbac` is the optional
managed RBAC service over it, while non-RBAC roles are app/provider claims).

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

## Guards and adapters

| Package | Purpose | Key dependencies |
|---|---|---|
| `hex/auth/http` (import `authhttp`) | Session guard, `Attempt`/`Login`/`Logout`, `Require`/`Optional` middleware, route `Can`/`CanNamed`/`Require` helpers, default login throttle | `hex/auth`, `hex/session`, `hex/session/http`, `hex/ratelimit`, `hex/log`, Echo v5 |
| `hex/auth/basic` | Stateless HTTP Basic guard with TLS requirement and `WWW-Authenticate` | `hex/auth`, Echo v5, `hex/log` |
| `hex/auth/file` | htpasswd-compatible `UserProvider[User]` + `PasswordProvider[User]` | `hex/auth`, `hex/hash`, `x/crypto/bcrypt` |
| `hex/auth/provider` | `auth.toml`/`auth.cue` defaults, guard/provider selection, lifecycle and container bindings | adapters, `hex/config`, `hex/session/provider`, `hex/container` |
| `hex/auth/rbac/provider` | `auth.toml`/`auth.cue` `[rbac]` defaults/schema, neutral `authz_rules` SQL adapter/enforcer lifecycle, RBAC auth enrichment bindings | `hex/auth/rbac`, `hex/policy/sql`, `hex/config`, `hex/container`, `hex/errors`, `hex/log`, `hex/policy`, `hex/provider` (resolves bound `*sql.DB` from `hex/db`) |

### Session guard (`hex/auth/http`)

`NewSessionGuard(SessionOptions[T])` requires `Provider auth.UserProvider[T]`
and accepts `Passwords auth.PasswordProvider[T]` (falling back to the provider
when it also implements the password port). Options include `Throttle`
(nil uses the default), `DisableThrottle`, `SessionKey` (default
`authhttp.SessionUserKey` = `"auth.user_id"`), and `IPFunc` (default extracts
the host from `Request.RemoteAddr` without trusting forwarding headers).

| Method | Behaviour |
|---|---|
| `Optional() echo.MiddlewareFunc` | Loads session user when present; otherwise installs canonical anonymous principal. Stale sessions (user no longer resolves) are destroyed and their cookie cleared; backend failures other than missing/unauthorized propagate. |
| `Require() echo.MiddlewareFunc` | Performs the same load and returns canonical `unauthorized` (401) when no authenticated Principal is present. Never returns 403; authorization denies later. |
| `Attempt(c, auth.Credentials) (*T, Principal, error)` | Checks throttle per IP+identifier, verifies via PasswordProvider, rotates/creates the session, stores Principal ID under the session key, binds Principal+user into request context. Invalid credentials/missing accounts return the same `auth.ErrInvalidCredentials`; exhausted throttle returns canonical `ErrRateLimited`. |
| `Login(c, user, principal) error` | For already-verified identities: validates identity, rotates/creates session, stores Principal ID, binds context. Session rotation triggers CSRF rotate hooks registered by `hex/web/csrf`. |
| `Logout(c) error` | Destroys the active session and expires the cookie via `sessionhttp.Logout`; triggers CSRF destroy hooks (token cleared, XSRF cookie expired) and switches request context to anonymous. |
| `SessionKey() string` | Returns the configured session value key. |

`Attempt`/`Login`/`Logout` operate on `*echo.Context` because they write the
session cookie and rotate/destroy the server-side session. The guard does not
reimplement cookies, CSRF, web errors, security headers, or CORS: it calls
`hex/session/http` helpers and relies on `hex/web/csrf` hooks. Authenticated
requests also attach `log.WithPrincipal(ctx, principal.ID)` so one boundary
error report carries actor correlation without putting the principal in public
payloads. Middleware order: session load → auth guard → CSRF → authz → handler.
The generated auth scaffold installs global session → optional auth guard →
CSRF → route guards in that order.

`ThrottleOptions` configures the `hex/ratelimit`-backed login throttle:
`Disabled` (false default), `Limit` (5), `Window` (15m), `CountAttempts`
(false = failure-only: successes do not consume tokens), `MaxKeys` (4096).
Keys hash client IP + lowercased/trimmed identifier in memory and never store
passwords. `DefaultThrottleOptions`, `NewThrottle`, and `Throttle.Options`
expose the policy. The auth core never imports `hex/ratelimit`.

### Basic guard (`hex/auth/basic`)

`basic.New(Options[T])` requires `Provider auth.PasswordProvider[T]` and
accepts `Realm` (default `"Restricted"`), `AllowPlainHTTP` (default false),
and `IsTLS func(*http.Request) bool` (default `req.TLS != nil`, useful behind a
trusted proxy). `Require()` authenticates every request; `Optional()` continues
as anonymous when no Authorization header is present but still rejects a
present invalid header.

- Parses standard `Authorization: Basic <base64(user:pass)>` credentials
  (supports padded or raw base64), rejects malformed/overlong headers, and
  never logs credentials.
- Sets `Principal` + typed user in request context; creates no session, sets no
  cookie, and uses no CSRF.
- Missing/malformed/invalid credentials return canonical `unauthorized` (401)
  with `WWW-Authenticate: Basic realm="..."`.
- Plain HTTP is rejected with the same generic 401 by default and warns once;
  `AllowPlainHTTP` is for local development only. Realms reject quotes,
  backslashes, control characters, and overlong values with
  `ErrInvalidConfig`.
- Internal provider failures propagate (for example 503) without a Basic
  challenge.

### htpasswd provider (`hex/auth/file`)

`file.Provider` satisfies `auth.UserProvider[file.User]` and
`auth.PasswordProvider[file.User]`; `file.User` carries `Username` (also the
Principal ID). Loaders:

| Loader | Writable via `SetPasswordHash` |
|---|---|
| `file.FromFS(fsys, path, opts...)` | No (`ErrReadOnly`) |
| `file.FromPath(path, opts...)` | Yes, atomic 0600 rewrite preserving comments/blanks |
| `file.FromBytes(data, opts...)` | No |
| `file.FromString(data, opts...)` | No |
| `file.FromReader(reader, opts...)` | No |

Options include `WithRoles(map[string][]string)` (static Principal role
claims) and `WithMaxBytes` (default `DefaultMaxBytes` = 1 MiB). Parsing rules:
lines are `user:hash`; blank lines and `#` comments are ignored; malformed
lines return `ErrMalformedEntry`, duplicate usernames return `ErrDuplicateUser`,
unknown/malformed hashes return `ErrInvalidHash`. Supported hashes are Argon2id
PHC (validated with `hash.ValidatePasswordHash`, verified with
`hash.VerifyPassword`) and bcrypt (`$2a$`, `$2b$`, `$2y$` via
`golang.org/x/crypto/bcrypt`). Generated entries should use Argon2id.

`FromPath` rejects symlinks, non-regular files, and group/world permissions on
Unix (`ErrInsecurePermissions`) and opens with no-follow semantics. `Authenticate`
returns the same generic `auth.ErrInvalidCredentials` for unknown users and
wrong passwords; missing accounts still run a dummy Argon2id verification to
avoid trivial timing enumeration. `SetPasswordHash` accepts an already-hashed
Argon2id/bcrypt string (never plaintext), validates it, and updates or appends
an entry in path-backed providers. There is no separate memory provider: use
string/bytes/FS loaders for tests and demos.

### Provider and config (`hex/auth/provider`)

`Provider[T]` contributes embedded `auth.toml`/`auth.cue` via `Configs()`:

```toml
guard = "session"   # session | basic | file
provider = "custom" # custom | file

[basic]
realm = "Restricted"
allow_plain_http = false

[file]
path = "config/users.htpasswd"

[throttle]
enabled = true
limit = 5
window = "15m"
failure_only = true
max_keys = 4096
```

`guard = "file"` is HTTP Basic backed by the htpasswd file provider (forces
`provider = "file"`); `guard = "basic"` uses the custom provider or htpasswd
file source. Direct `HEX_AUTH_*` environment variables override config values:
`HEX_AUTH_GUARD`, `HEX_AUTH_PROVIDER`, `HEX_AUTH_BASIC_REALM`,
`HEX_AUTH_BASIC_ALLOW_PLAIN_HTTP`, `HEX_AUTH_FILE_PATH`,
`HEX_AUTH_THROTTLE_ENABLED`, `HEX_AUTH_THROTTLE_LIMIT`,
`HEX_AUTH_THROTTLE_WINDOW`, `HEX_AUTH_THROTTLE_FAILURE_ONLY`,
`HEX_AUTH_THROTTLE_MAX_KEYS`. Invalid values fail Boot with
`auth.invalid_config`.

Provider fields: `UserProvider`/`PasswordProvider` (custom ports), `Factory`
(Boot-time custom provider factory), `FileMapper` (map htpasswd username into
application `T`; required unless `T` is `file.User`; the returned Principal ID
must equal the htpasswd username so session lookups resolve the same account,
otherwise callers get `auth.provider.file_identity_mismatch`), `FileFS` (load
htpasswd from an `fs.FS`), `IPFunc`, `Enricher`/`EnricherBinding` (optional
`PrincipalEnricher`; explicit `Enricher` wins, otherwise Boot/Reload resolves
the default `rbac.enricher` container binding and treats a disabled RBAC
provider as absent), and binding overrides (`Binding`, `Namespace`,
`SessionBinding`, `SessionConfigBinding`).

When an enricher is active, `Services.Users`/`Passwords` are wrapped so every
`FindByID`/`Authenticate` result has `Principal.Roles` enriched before guards
bind it into context; this applies uniformly to custom, session, basic, and
file providers. If the enricher also implements context installation (RBAC
does), `Services.Require`/`Optional` and successful `Attempt`/`Login` install
its Service into request context so `rbac.Authorize`/`Require` and the
`Allow`/`Collection`/`Named`/`Resource` ability helpers work without manual
midware. Register `hex/auth/rbac/provider` before `hex/auth/provider` so the
enricher binding is Booted when auth resolves it.

Bindings after Boot:

| Key | Type |
|---|---|
| `auth` (`<Binding>`) | `*authprovider.Services[T]` |
| `auth.config` | `*authprovider.Config` |
| `auth.guard` | `authprovider.Guard[T]` |

`Services[T]` exposes `Config`, `Guard`, `Session`, `Basic`,
`SessionMiddleware`, `File`, `Users`, `Passwords`, `Throttle`, plus
`Require`/`Optional` and `Attempt`/`Login`/`Logout` (the session operations
return `ErrSessionGuardRequired` on stateless guards). Lifecycle: **Register**
only installs lazy singleton closures (no I/O, no `container.Make`, no
goroutine); **Boot** resolves config, session manager/cookie config for session
guards, custom provider/factory, and htpasswd file; **Shutdown** clears
services and cached bindings; **Reload** rebuilds from current config/provider/
file and keeps previous services when rebuild fails. Resolving bindings before
Boot or after Shutdown returns `auth.not_initialized`.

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
`update→update`, `destroy→delete`, custom by action name) and dispatcher
integration live in `hex/model/authz`: collection/named abilities are checked
in the dispatcher, while resource abilities are deferred to resource-loading
controllers/route guards and are never fetched or double-checked by the
dispatcher. See [[Model authorization]].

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

Route middleware helpers live in `hex/auth/http` (no transport imports in
`hex/auth`):

| Helper | Signature | Semantics |
|---|---|---|
| `authhttp.Can` | `func Can[T any](ability string, load ResourceLoader[T]) echo.MiddlewareFunc` | Loads `*T` via `load` first (loader error such as 404 short-circuits), then evaluates `auth.Can` on the loaded resource, stores it for `authhttp.ResourceFrom[T]`, and continues. No nil-resource callbacks. |
| `authhttp.CanNamed` | `func CanNamed(ability string) echo.MiddlewareFunc` | Evaluates a named standalone ability with no resource (`auth.CheckNamed`). |
| `authhttp.Require` | `func Require() echo.MiddlewareFunc` | HTTP wrapper around `auth.Require`: 401 unless authenticated, never 403. |
| `authhttp.ResourceFrom` | `func ResourceFrom[T any](ctx) (*T, bool)` | Returns the resource loaded by `Can` earlier in the request. |

### 401 vs 403, 404-before-403, and default deny

- **401 `unauthorized`**: authentication is missing, anonymous, or a policy
  requires authentication. Any policy denial for an unauthenticated caller is
  normalized to `unauthorized`.
- **403 `forbidden`**: the caller is authenticated but the policy, missing
  ability, or missing resource type denied the action.
- **404 before 403**: resource-loading controllers and `authhttp.Can` route
  guards load the resource first, returning `not_found` (404) when it does not
  exist, and only then evaluate ownership/resource abilities (anonymous 401,
  denied 403). The model dispatcher never fetches resources for ownership
  policy; `modelauthz.Policy` checks collection/named abilities and defers
  defined resource abilities to the loader/controller. This keeps non-existent
  resources indistinguishable from inaccessible ones where required and prevents
  double or contradictory decisions.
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

## Optional RBAC (`hex/auth/rbac`)

For the complete managed RBAC API, schema, CLI, and provider reference see
[[RBAC management]]; for the task walkthrough see [[Manage roles with RBAC]].
`hex/auth/rbac` is the optional managed RBAC service over `hex/policy` and
Casbin. It imports only the standard library, `hex/auth`, `hex/errors`, and
`hex/policy` — never HTTP, sessions, models, providers, generators, database
glue, or Casbin directly. There is no second policy wrapper, DSL, or HRN
registry.

Build the default RBAC model (role hierarchy, resource/action `*` wildcards,
and explicit allow/deny effects with deny precedence) with `NewEnforcer` over
any `policy.Adapter` (such as `hex/policy/sql`), or pass an existing
four-token model `policy.Enforcer` to `New`. Install the service in request
context with `WithService` when using the ability helpers.

| Symbol | Signature | Notes |
|---|---|---|
| `NewEnforcer` | `func NewEnforcer(adapter policy.Adapter) (*policy.Enforcer, error)` | Builds the default hex RBAC model over the existing `hex/policy` wrapper. |
| `New` | `func New(enforcer *policy.Enforcer) (*Service, error)` | Wraps a compatible enforcer; validates the four-token `p` and two-token `g` assertions. |
| `AssignRole` | `func (s *Service) AssignRole(ctx, subject, role string) error` | Idempotent `g` assignment; supports role hierarchy; rejects self-assignment and cycles. |
| `RemoveRole` | `func (s *Service) RemoveRole(ctx, subject, role string) error` | Removes the direct role assignment; idempotent. |
| `Grant` | `func (s *Service) Grant(ctx, subject, resource, action string, effect Effect) error` | Adds a permission `p` rule with explicit `EffectAllow` or `EffectDeny`; resource/action may be `*`. |
| `Revoke` | `func (s *Service) Revoke(ctx, subject, resource, action string, effects ...Effect) error` | Removes exact-effect or all-effect grants for the triple; idempotent. |
| `Roles` | `func (s *Service) Roles(ctx, subject string) ([]string, error)` | Effective direct+inherited roles in deterministic sorted order. |
| `Permissions` | `func (s *Service) Permissions(ctx, subject string) ([]Permission, error)` | Effective direct+inherited resource/action/effect permissions, sorted. |
| `Allows` | `func (s *Service) Allows(ctx, principal auth.Principal, resource, action string) (bool, error)` | Boolean permission decision; unauthenticated principals yield false. |
| `Authorize` | `func (s *Service) Authorize(ctx, principal auth.Principal, resource, action string) error` | nil, canonical unauthorized, or canonical forbidden with action/resource attrs (403). |
| `WithService` / `ServiceFrom` | context install/read | Makes the service available to RBAC ability helpers. |
| `Enricher` / `Enrich` | `func (e *Enricher) Enrich(ctx, principal auth.Principal) (auth.Principal, error)` | Replaces `Principal.Roles` with RBAC effective roles (single role source when enabled). |

### Option A enforcement and ability helpers

Typed `auth.Authorizer` / `CollectionAbilities[T]` / `ResourceAbilities[T]` /
`Define` abilities remain the single authorization spine. RBAC answers
permission-grant questions *inside* ability callbacks and never replaces or
bypasses `auth.Authorizer`; ownership/domain checks stay typed Go. Missing
abilities or a missing `Authorizer` still deny even when RBAC would allow.

| Helper | Signature | Use |
|---|---|---|
| `Allow` | `func Allow(resource, action string) auth.PolicyFunc` | Collection or named ability policy checking the RBAC permission. |
| `Collection` | `func Collection(resource, action string) auth.PolicyFunc` | Collection-intent alias of `Allow`. |
| `Named` | `func Named(resource, action string) auth.PolicyFunc` | Named-ability-intent alias of `Allow`. |
| `Resource` | `func Resource[T any](resource, action string) auth.ResourceFunc[T]` | Resource ability policy for `*T`; ignores resource value for RBAC so ownership checks stay Go. |
| `Authorize` | `func Authorize(ctx, principal auth.Principal, resource, action string) error` | Imperative helper inside a custom ability callback; maps to canonical unauthorized/forbidden. |
| `Require` | `func Require(ctx, principal auth.Principal, resource, action string) error` | Strict alias of `Authorize`. |

```go
authorizer, err := auth.NewAuthorizer(
    auth.Collection[Widget](auth.CollectionAbilities[Widget]{
        "viewAny": rbac.Collection("widget", "list"),
    }),
    auth.Resource[Widget](auth.ResourceAbilities[Widget]{
        auth.AbilityUpdate: func(ctx context.Context, p auth.Principal, w *Widget) error {
            if w.OwnerID != p.ID {
                return auth.Deny(auth.AbilityUpdate, w)
            }
            return rbac.Authorize(ctx, p, "widget", "update")
        },
    }),
    auth.Define("reports.export", rbac.Named("reports", "export")),
)
ctx = rbac.WithService(auth.WithAuthorizer(auth.WithPrincipal(ctx, p), authorizer), service)
```

### Single role source and enrichment

When RBAC is enabled it is the authoritative role source: `Enricher.Enrich`
replaces `Principal.Roles` with RBAC roles (direct + inherited, sorted) and
clears stale custom claims; anonymous principals receive no roles. Generated
users need no `roles` column or `user_roles` table. Applications that do not
enable RBAC keep provider/IdP custom claims in `Principal.Roles` (the non-RBAC
path) and do not use the enricher. Do not maintain both role sources at once.

RBAC validation and policy failures use canonical errors with generic safe
messages; denial errors include only `action` and `resource` attributes and
never roles, subjects, effects, or policy rows.

### RBAC provider (`hex/auth/rbac/provider`)

`Provider` contributes embedded `auth.toml`/`auth.cue` defaults and schema for
the `[rbac]` table in the `auth` namespace via `Configs()`:

```toml
[rbac]
enabled = true
dialect = "" # empty derives from database.driver; SQLite default
```

`auth.rbac.enabled` and `auth.rbac.dialect` are overridden by direct environment
variables `HEX_RBAC_ENABLED` and `HEX_RBAC_DIALECT`; invalid booleans or
unknown dialects fail Boot with `auth.rbac.invalid_config` (`field` =
`enabled`/`dialect`). Disabled (`enabled = false`) skips database/enforcer
resolution, leaves custom `Principal.Roles` claims untouched, and makes the
component bindings return `auth.rbac.disabled`.

Register `hex/config` (including `rbacprovider.Configs()` and the database
provider's defaults), `hex/db` or a `*sql.DB` binding, this provider, then
`hex/auth/provider` (and `hex/session/provider` for session guards). The
provider resolves the `*sql.DB` from `"db"` (or `DBBinding`), constructs the
neutral `hex/policy/sql` adapter over `authz_rules`, builds the RBAC
Enforcer/Service/Enricher with `hex/auth/rbac`, loads stored rules, and binds
them. It never owns the database and never runs migrations; applications own
the `authz_rules` migration generated from `hex/policy/sql`.

Provider fields: `Binding` (default `"rbac"`), `Namespace` (default `"auth.rbac"`),
`DBBinding` (`"db"`), `DBNamespace` (`"database"`).

Bindings after Boot:

| Key | Type |
|---|---|
| `rbac` (`<Binding>`) | `*rbacprovider.Services` (`Config`, `Enforcer`, `Service`, `Enricher`) |
| `rbac.config` | `*rbacprovider.Config` |
| `rbac.service` | `*rbac.Service` |
| `rbac.enricher` | `*rbac.Enricher` (consumed by `hex/auth/provider`) |
| `rbac.enforcer` | `*policy.Enforcer` |

Lifecycle: **Register** only installs lazy singleton closures (no I/O, no
`container.Make`, no goroutine); **Boot** resolves config/database, loads
`authz_rules`, and activates bindings; **Reload** reloads rules in place on
the existing enforcer when database and dialect are unchanged, preserving the
Enforcer/Service/Enricher objects consumed by auth guards (otherwise it builds
a replacement transactionally and keeps previous services on failure);
**Shutdown** clears state and cached bindings without closing the database.
Resolving bindings before Boot or after Shutdown returns
`auth.rbac.not_initialized`. Role/permission mutations through `Service`
persist through `authz_rules` via the neutral adapter, and external DB changes
become visible after `Reload`/`LoadPolicy`.

## Errors

| Error | Code | Kind | When |
|---|---|---|---|
| `ErrUnauthorized` | `unauthorized` | `unauthorized` | Missing/anonymous authentication or auth-required policy denial (401). |
| `ErrInvalidCredentials` | `unauthorized` | `unauthorized` | Generic invalid login credentials from guards/password providers; never reveals account existence (401). |
| `ErrForbidden` / `Deny` | `forbidden` | `forbidden` | Authenticated denial, missing ability/type, or explicit `Deny` (403). |
| `ErrInvalidPolicy` | `auth.invalid_policy` | `invalid_argument` | Empty action, nil callback, or duplicate ability in `NewAuthorizer`. |
| `ErrNilResource` | `auth.nil_resource` | `invalid_argument` | Resource ability evaluated with a nil `*T`; no callback runs. |
| `rbac.ErrInvalid` | `auth.rbac.invalid_request` | `invalid_argument` | Invalid RBAC argument/effect/model/enforcer or nil service. |
| `rbac.ErrPolicy` | `auth.rbac.policy_failed` | `internal` | Underlying policy enforcer failed; public message/attrs stay generic. |
| `rbacprovider.ErrInvalidConfig` | `auth.rbac.invalid_config` | `invalid_argument` | Invalid RBAC provider setting or dialect selection. |
| `rbacprovider.ErrNotInitialized` | `auth.rbac.not_initialized` | `unavailable` | RBAC binding resolved before Boot or after Shutdown. |
| `rbacprovider.ErrDisabled` | `auth.rbac.disabled` | `unavailable` | RBAC service/enricher/enforcer binding resolved while disabled. |
| `authhttp.ErrRateLimited` | `rate_limited` | `rate_limited` | Login throttle budget exhausted (429), before credential verification. |
| `authhttp.ErrInvalidConfig` | `auth.http.invalid_config` | `invalid_argument` | Invalid session guard options or throttle configuration. |
| `authhttp.ErrInvalidLogin` | `auth.http.invalid_login` | `invalid_argument` | `Login` without a typed user or authenticated Principal ID. |
| `authhttp.ErrPasswordProviderMissing` | `auth.http.password_provider_missing` | `unavailable` | `Attempt` without a `PasswordProvider`. |
| `sessionhttp.ErrMiddlewareMissing`/session errors | `session.http.*` | varies | Session middleware missing or cookie/store failure from `hex/session/http`. |
| `basic.ErrInvalidConfig` | `auth.basic.invalid_config` | `invalid_argument` | Nil provider or unsafe Basic realm. |
| `file.ErrInvalidConfig` | `auth.file.invalid_config` | `invalid_argument` | Nil source, empty path, invalid options. |
| `file.ErrMalformedEntry` | `auth.file.malformed_entry` | `invalid_argument` | Line missing user:hash shape or invalid username. |
| `file.ErrInvalidHash` | `auth.file.invalid_hash` | `invalid_argument` | Unknown/malformed hash (never plaintext). |
| `file.ErrDuplicateUser` | `auth.file.duplicate_user` | `invalid_argument` | Same username defined more than once. |
| `file.ErrTooLarge` | `auth.file.too_large` | `invalid_argument` | htpasswd source exceeds byte limit. |
| `file.ErrInsecurePermissions` | `auth.file.insecure_permissions` | `invalid_argument` | Symlink/non-regular/group-or-world-accessible path. |
| `file.ErrReadOnly` | `auth.file.read_only` | `invalid_argument` | `SetPasswordHash` on a non-path source. |
| `file.ErrInvalidUser` | `auth.file.invalid_user` | `invalid_argument` | Invalid username for `SetPasswordHash`. |
| `file.ErrWrite` | `auth.file.write_failed` | `unavailable` | Atomic htpasswd rewrite failed. |
| `provider.ErrInvalidConfig` | `auth.invalid_config` | `invalid_argument` | Invalid provider config/selection/required dependency. |
| `provider.ErrNotInitialized` | `auth.not_initialized` | `unavailable` | Auth binding resolved before Boot or after Shutdown. |
| `provider.ErrSessionGuardRequired` | `auth.session_guard_required` | `invalid_argument` | Session operation on a stateless guard. |
| `provider.ErrFileIdentityMismatch` | `auth.provider.file_identity_mismatch` | `invalid_argument` | FileMapper returned a Principal ID different from the htpasswd username. |
| `modelauthz.ErrInvalidConfig` | `model.authz.invalid_config` | `invalid_argument` | `NewPolicy` received a nil Authorizer or invalid action binding override. |

See [[Errors]] for envelopes, reporting, and HTTP status mapping.

## Generated auth scaffold

`hex init --auth` and `hex make auth` (`--guard session|basic|file`,
`--rbac`, `--dialect`) emit app-owned auth code using the generator service:
an auth-safe `domain/user` model (hidden `password_hash`, default CRUD
actions disabled), a SQL `UserAuthRepository` implementing
`auth.UserProvider[T]` and `auth.PasswordProvider[T]` over `hex/db` and
`hex/hash`, `app/provider/auth.go` wiring session/basic/file guards plus an
example `Authorizer`, `config/auth.toml`, `/login`/`/logout`/`/me`
handlers/routes, a `user create` CLI command, `myapp key generate`, and
idempotent `users`/`sessions` migrations. Session-auth scaffolds also mount
`hex/web/csrf` globally, supply the `csrfToken`/`csrfField` template helpers
through `hex/view/provider`, and emit CSRF meta tags, hidden `_csrf` form
fields, and JS/TS HTMX/fetch/XSRF helpers when a frontend is present. The
generated `User` has no roles column and no `user_roles` table; default auth
stays role-free. Custom apps can replace the generated
`authprovider.Provider` wiring with their own
`UserProvider`/`PasswordProvider` implementation.

`--rbac` (requires a database) opts into managed RBAC: an idempotent
`<ts>_create_authz_rules.{up,down}.sql` migration from `hex/policy/sql`
(neutral `kind`/`subject`/`object`/`action`/`effect` columns — no
`casbin_rule`/`ptype`/`v0..v5`), `app/provider/rbac.go` wiring
`hex/auth/rbac/provider` into `app/boot.go` after the database and before
`provider.Auth()`, `[rbac] enabled = true` / `dialect = ""` settings in
`config/auth.toml`, `rbacprovider.Configs()` in `app/provider/config.go`,
Option A `rbac.Named`/`rbac.Collection`/`rbac.Authorize`/`rbac.Require`
helpers inside the typed `Authorizer`, and `rbac
assign/remove/grant/revoke/list` app CLI commands. See
[[Manage roles with RBAC]] for the end-to-end scaffold walkthrough and
[[RBAC management]] for the exact schema/API contract; see
[[Authorize requests with auth]] for the base auth scaffold and [[CSRF]] for
the frontend snippet contract.

## Security notes

- Keep `Principal.Attributes` to cheap, non-secret identity claims; policies
  receive the principal and loaded resource pointer, not the application user
  type. Policies needing repository data capture it explicitly.
- Never place passwords, session IDs, or raw tokens in `Principal.Attributes`,
  policy errors, or `Deny` resources; `Deny` only extracts an ID.
- Load resources before ownership checks (404 before 403) with
  `authhttp.Can`/controllers, and avoid checking the same ability twice in both
  a route guard and a handler with different rules; the dispatcher defers
  defined resource abilities instead of re-checking them.
- CLI/REPL work may run with `auth.System()`; anonymous/unauthenticated requests
  stay `auth.Anonymous()` and receive canonical 401. See [[Model authorization]]
  for projection context wiring.
- `Authorizer` is immutable after `NewAuthorizer`; do not add a global mutable
  facade. Install one authorizer per application context/request and reuse it
  concurrently.
- There is no `AuthRoles()` interface, HRN parser, resource registry, resolver,
  or mandatory role table. Default auth scaffolds generate no roles schema;
  optional managed RBAC uses the separate `--rbac` path over
  `hex/auth/rbac/provider` and `hex/policy/sql`.
- Use `Require`/`Check` core errors and let the shared HTTP boundary map 401/403;
  auth middleware adapters do not invent new error shapes.

Related: [[Authorize requests with auth]], [[RBAC management]], [[Manage roles with RBAC]],
[[Model authorization]], [[Session]], [[CSRF]], [[HTTP server]], [[Errors]], and
[[Threat model and security checklist]].
