---
title: Authorize requests with auth
summary: "Use hex/auth and its session/basic/file guards and providers to model principals and typed users, authenticate via sessions, HTTP Basic or htpasswd, throttle logins, define split collection/resource and named abilities, and return canonical 401/403/404 decisions."
aliases: [auth guide, authentication, authorization guide, authz guide, principal context, abilities guide]
tags: [guides, security]
owner: "@jordanbrauer"
verified_until: 2027-06-18
---

# Authorize requests with auth

`hex/auth` is the transport-free core for identity and authorization. This
guide builds principals and typed users, implements provider ports with fakes,
authenticates browser sessions and HTTP Basic clients, loads htpasswd files,
throttles login attempts, defines collection/resource/named abilities, and
returns canonical 401/403 decisions with safe metadata. The complete API lives
in [[Auth]]; error shapes are in [[Errors]]. HTTP guards, sessions, basic/file
providers, and middleware wrap this core in adapter packages.

The adapter packages follow the same layering:

| Package | Owns | Depends on |
|---|---|---|
| `hex/auth/http` | Session guard, `Attempt`/`Login`/`Logout`, `Require`/`Optional` middleware, route `Can`/`CanNamed`/`Require` helpers, default login throttle | `hex/auth`, `hex/session`, `hex/session/http`, `hex/ratelimit`, `hex/log` |
| `hex/model/authz` | Model action → split ability mapping and dispatcher `model.Policy` adapter | `hex/auth`, `hex/model`, `hex/errors` |
| `hex/auth/basic` | Stateless HTTP Basic guard with TLS requirement and `WWW-Authenticate` | `hex/auth`, `hex/log` |
| `hex/auth/file` | htpasswd `user:hash` loader/provider (Argon2id + bcrypt) | `hex/auth`, `hex/hash`, `x/crypto/bcrypt` |
| `hex/auth/provider` | Embedded `auth.toml`/`auth.cue`, guard/provider selection, lifecycle, container bindings | the adapters, `hex/config`, `hex/session/provider` |
| `hex/auth/rbac` | Optional managed RBAC service, role enrichment, and Option A ability helpers over `hex/policy` | `hex/auth`, `hex/errors`, `hex/policy` |
| `hex/auth/rbac/provider` | `auth.toml`/`auth.cue` `[rbac]` defaults/schema, neutral `authz_rules` SQL adapter/enforcer lifecycle, auth enrichment bindings | `hex/auth/rbac`, `hex/policy/sql`, `hex/config`, `hex/container`, `hex/errors`, `hex/log`, `hex/policy`, `hex/provider` (resolves bound `*sql.DB` from `hex/db`) |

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
instance. Use `authhttp.Can` on Echo routes and read the loaded `*T` back with
`authhttp.ResourceFrom[T]` instead of fetching twice:

```go
loader := func(c *echo.Context) (*Widget, error) {
	widget, err := repo.Get(c.Request().Context(), c.Param("id"))
	if err != nil {
		return nil, err // missing -> 404 before authz
	}
	return widget, nil
}

srv.Echo().PATCH("/widgets/:id", updateWidget,
	guard.Require(), // authenticate (401)
	authhttp.Can(auth.AbilityUpdate, loader), // load -> 404, authorize -> 403
)

func updateWidget(c *echo.Context) error {
	widget, _ := authhttp.ResourceFrom[Widget](c.Request().Context())
	return actOnWidget(c, widget)
}
```

`authhttp.Can` returns loader errors (including 404) before authorization;
anonymous callers with an existing resource get canonical 401 and authenticated
denials get canonical 403 with safe `action`/`resource_type`/`resource_id`
attributes. A nil resource never reaches a policy callback. `authhttp.CanNamed`
guards named standalone abilities with no resource, and `authhttp.Require()` is
the HTTP counterpart of `auth.Require` (authentication only, never 403).

For models, wire `hex/model/authz` into the dispatcher policy seam with
`model.WithPolicy(policy)`. `modelauthz.Policy[T]` checks collection abilities
(`index→viewAny`, `store→create`, custom overrides) and named abilities in the
dispatcher with default deny, and defers defined resource abilities
(`show→view`, `update→update`, `destroy→delete`, resource custom) to the
resource-loading controller/route guard above. The dispatcher never fetches
resources for ownership policy and never double-checks the controller decision;
missing collection/named abilities still deny (401 anonymous, 403
authenticated). Apps without a policy keep existing behavior; enabling authz
default-denies missing abilities. See [[Model authorization]] for action
mapping, routes, and projection context.

`auth.System()` is the canonical authenticated system principal for CLI/REPL
work; `auth.Anonymous()` is unauthenticated. Pass a system context to model
projections that should run trusted: `modellua.Options.Context` (or the
Lua provider's `Context` field) for Lua/REPL, and `root.ExecuteContext(ctx)` for
Cobra CLI commands. The MCP projection uses its request context; without a
principal, policies see anonymous and deny. Restrict exposed actions with
`Options.Actions`/`WithoutCRUD` on projections that should not call resource
actions without a controller guard.

`hex/auth` does no HTTP work itself; guards set the `auth.Principal` and the
shared log principal correlation (so one boundary error report carries the
actor ID without exposing it publicly), while HTTP middleware adapters wrap
`Require`/`Can` checks with the shared error boundary. See [[Session]],
[[CSRF]], [[HTTP server]], and [[Threat model and security checklist]] for the
surrounding security stack.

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

## Authenticate browser sessions

`hex/auth/http` (import name `authhttp`) is the Echo v5 session guard. Mount the
`hex/session/http` cookie middleware first, then the guard middleware, then
`hex/web/csrf` for cookie-authenticated mutations:

```go
guard, err := authhttp.NewSessionGuard(authhttp.SessionOptions[domain.User]{
	Provider:  userProvider, // auth.UserProvider[domain.User]
	Passwords: userProvider, // auth.PasswordProvider[domain.User]
})
if err != nil {
	return err
}

sessionMW, err := sessionhttp.New(sessionhttp.Options{Manager: manager})
if err != nil {
	return err
}

csrfMW, err := csrf.New(csrf.Options{})
if err != nil {
	return err
}

// Order: session load -> auth guard -> CSRF -> handler.
srv.Echo().Use(sessionMW.Handler())

// Login/logout stay reachable: optional auth first, then CSRF.
srv.Echo().POST("/login", loginHandler, guard.Optional(), csrfMW.Handler())
srv.Echo().POST("/logout", logoutHandler, guard.Optional(), csrfMW.Handler())

// Protected routes require auth before CSRF runs.
srv.Echo().GET("/dashboard", dashboard, guard.Require(), csrfMW.Handler())
```

`Attempt` verifies credentials through the password provider, applies the
default login throttle keyed per IP + identifier, rotates or creates the
session, stores the Principal ID under `authhttp.SessionUserKey`, and binds
both `auth.Principal` and the typed user into the request context:

```go
func loginHandler(c *echo.Context) error {
	_, principal, err := guard.Attempt(c, auth.Credentials{
		Identifier: c.FormValue("email"),
		Password:   c.FormValue("password"),
	})
	if err != nil {
		return err // generic unauthorized (401) or canonical rate_limited (429)
	}

	return c.JSON(http.StatusOK, map[string]string{"id": principal.ID})
}
```

`Login(c, user, principal)` performs the same session rotation for an identity
verified elsewhere (for example an SSO handoff). `Logout(c)` destroys the
active session and expires the session cookie. Both rely on the lifecycle hooks
owned by adjacent packages: session rotation triggers the CSRF token rotate
hook registered by `hex/web/csrf`, and logout triggers the destroy hook that
clears the server-side CSRF token and expires the optional XSRF cookie. Do not
reimplement cookies or CSRF tokens in login/logout handlers.

Middleware modes:

- `Optional()` loads the session user when present and otherwise installs the
  canonical anonymous principal, so login/logout and public pages stay
  reachable.
- `Require()` loads the session and returns canonical `unauthorized` (401)
  when no authenticated Principal is present. It never returns 403: this layer
  only authenticates. Authenticated callers denied by `Authorizer`/`auth.Check`
  receive `forbidden` (403) from the later authz layer.

Invalid credentials return the same generic `auth.ErrInvalidCredentials` error
whether the account exists or the password is wrong. Stale sessions whose user
no longer resolves are destroyed and their cookie cleared; backend failures
other than missing/unauthorized propagate instead of silently authenticating.

## Protect APIs with HTTP Basic

`hex/auth/basic` verifies HTTP Basic credentials through
`auth.PasswordProvider`, binds Principal and typed user per request, and is
stateless: it creates no session, writes no cookie, and does not use CSRF.

```go
guard, err := basic.New(basic.Options[domain.User]{
	Provider: userProvider,
	Realm:    "Admin",
})
if err != nil {
	return err
}
srv.Echo().GET("/admin", adminHandler, guard.Require())
```

Missing, malformed, or invalid credentials return canonical `unauthorized`
(401) with `WWW-Authenticate: Basic realm="Admin"`. HTTP Basic repeats
credentials on every request, so the guard rejects non-TLS requests with the
same generic 401 by default and logs one warning. Enable `AllowPlainHTTP` only
for local development, or provide `IsTLS` when a trusted reverse proxy
terminates TLS. Credentials are never logged. Use `Optional()` when a route
should authenticate when a Basic header is present but continue anonymously
when it is absent; a present but invalid header is still rejected.

## Load htpasswd users

`hex/auth/file` implements `auth.UserProvider[file.User]` and
`auth.PasswordProvider[file.User]` over standard htpasswd lines
(`username:hash`). Blank lines and `#` comments are ignored. Both Argon2id PHC
hashes from `hex/hash` and bcrypt hashes from `golang.org/x/crypto/bcrypt` are
accepted; generate new files with Argon2id. Malformed lines, duplicate users,
unknown hash formats, and oversized sources fail at load with canonical errors.

```go
provider, err := file.FromString("alice:$argon2id$...\n# comment\nbob:$2b$...\n")
if err != nil {
	return err
}

// Or: file.FromFS(fsys, "users.htpasswd"), file.FromPath(path),
// file.FromBytes(data), file.FromReader(reader)
```

`FromPath` loads from the OS filesystem and supports `SetPasswordHash` through
an atomic 0600 rewrite; on Unix the file must be a regular non-symlink file
with no group or world permissions. `FromFS`, `FromBytes`, `FromString`, and
`FromReader` are read-only and return `file.ErrReadOnly` from `SetPasswordHash`.
The provider returns generic `auth.ErrInvalidCredentials` for unknown users and
wrong passwords; missing accounts still run a dummy Argon2id verification so
timing does not trivially enumerate them. There is intentionally no separate
memory provider: tests and demos use these loaders or a generated
`users.htpasswd`.

## Throttle login attempts

`SessionGuard.Attempt` applies a default throttle through `hex/ratelimit`,
keyed by client IP + identifier (hashed in memory). The default allows 5
failures per 15 minutes, bounded to 4096 keys; successful logins do not consume
the failure budget. Exhausted budgets return canonical `rate_limited`
(`errors.CodeRateLimited`, HTTP 429) before verifying credentials, without
revealing whether the account exists. Configure limits, window, key bound, or
count-all behavior through `authhttp.ThrottleOptions`; set `DisableThrottle` to
turn it off. The default IP extraction uses `Request.RemoteAddr` and ignores
forwarding headers; provide `SessionOptions.IPFunc` behind a trusted proxy.
`hex/auth` core remains independent of `hex/ratelimit`.

## Wire auth with hex/auth/provider

`hex/auth/provider` contributes `auth.toml` + `auth.cue` defaults and selects
the guard/provider during Boot:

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

`guard = "file"` selects HTTP Basic backed by the htpasswd file provider;
`guard = "basic"` pairs HTTP Basic with the configured custom or file provider.
Add `authprovider.Configs()` to `hex/config` sources and register the provider
after config (and after `hex/session/provider` for the session guard):

```go
kernel.Register(
	&configprovider.Provider{Sources: []fs.FS{
		authprovider.Configs(),
		sessionprovider.Configs(),
		config.Files,
	}},
	&sessionprovider.Provider{},
	&authprovider.Provider[domain.User]{
		UserProvider:     userProvider,
		PasswordProvider: userProvider,
	},
)
```

After Boot, resolve `*authprovider.Services[domain.User]` under `"auth"`
(config under `"auth.config"`, selected guard under `"auth.guard"`). Mount
`services.SessionMiddleware.Handler()` when present, then `services.Require()`
or `services.Optional()`, then CSRF. Register only binds lazy closures (no I/O,
no `container.Make`); Boot resolves config, session manager/cookie config,
providers/factory, and file contents; Shutdown clears bindings; `Reload`
rebuilds services from current config/provider/file while keeping the previous
services on failure. Direct `HEX_AUTH_*` environment variables override config
values, and a `Factory` can build the custom provider at Boot time. Use
`FileMapper` when a file-backed provider should map htpasswd usernames into an
application user type; the mapper's Principal ID must equal the htpasswd
username so session lookups resolve the same account (otherwise Boot/requests
return `auth.provider.file_identity_mismatch`). When no mapper is supplied, `T`
must be `file.User`.

## Enable managed RBAC with hex/auth/rbac/provider

For the optional `--rbac` managed path, see [[Manage roles with RBAC]] for the
end-to-end walkthrough (scaffold, role/permission CLI, Option A abilities,
custom-claim migration) and [[RBAC management]] for the exact API, schema, and
provider reference. Add `hex/auth/rbac/provider` after the
config/database/session providers and before `hex/auth/provider`:

```go
kernel.Register(
	&configprovider.Provider{Sources: []fs.FS{
		authprovider.Configs(),
		sessionprovider.Configs(),
		rbacprovider.Configs(),
		dbprovider.Configs(),
		config.Files,
	}},
	&dbprovider.Provider{},
	&sessionprovider.Provider{},
	&rbacprovider.Provider{},
	&authprovider.Provider[domain.User]{ /* ... */ },
)
```

`auth.toml` `[rbac]` defaults `enabled = true`; `auth.rbac.enabled`/
`HEX_RBAC_ENABLED` overrides it. The SQL dialect comes from `database.driver`.
The provider builds the neutral `hex/policy/sql` adapter over the bound `*sql.DB` and `authz_rules`
(applications own the migration), loads rules into the RBAC Enforcer/Service/
Enricher, and binds `rbac`, `rbac.config`, `rbac.service`, `rbac.enricher`,
and `rbac.enforcer`. `hex/auth/provider` picks up `rbac.enricher`, so custom,
session, basic, and file providers get RBAC-authoritative `Principal.Roles`
and authenticated requests receive the RBAC Service in context for the
`rbac.*` ability helpers. Disable RBAC with `enabled = false` (or the env
variable) to skip database/enforcer resolution and keep provider/IdP role
claims unchanged. `Reload` refreshes `authz_rules` in place on the existing
enforcer, preserving auth guard wiring; `Shutdown` clears bindings without
closing the shared database. See [[Auth]] for the full binding and lifecycle
contract.

## Scaffold password auth with the generators

`hex init --auth` and `hex make auth` generate app-owned password auth on top
of the packages in this guide. `hex init --auth` implies `--web`; use
`hex make auth` to add the same tree to an existing web app. The generated
code is editable and wired through the usual `// hex:*` markers:

- `domain/user/user.go` — a real `hex/model` `User` with `id`, unique
  `email`, `password_hash`, and readonly timestamps. `password_hash` is
  persisted but hidden from HTTP, Lua, CLI, JSON, YAML, and TOML; default CRUD
  actions are disabled in the catalog with `model.WithoutDefaultActions()` so
  no `/users` routes, MCP tools, Lua actions, or CLI model commands appear.
- `app/provider/models.go` — the User definition above `// hex:models` (or a
  new catalog provider) with the default actions disabled. Opt into an admin
  surface explicitly if you need one.
- `infrastructure/<dialect>/user_auth_repository.go` — a SQL adapter over
  `database/sql` and `hex/hash` implementing `auth.UserProvider[user.User]`
  and `auth.PasswordProvider[user.User]` (`FindByID`, `Authenticate`,
  `SetPasswordHash`) plus a `Create` helper. `Authenticate` returns generic
  `unauthorized` errors and still runs a dummy Argon2id verification for
  unknown accounts.
- `database/migrations/<ts>_create_users.{up,down}.sql` once, plus
  `<ts>_create_sessions.{up,down}.sql` when a database is configured. Re-runs
  keep existing migrations and never duplicate them.
- `app/provider/auth.go` — wires `hex/session/provider`,
  `hex/crypt/provider`, `hex/auth/provider` with the generated repository
  factory, binds an example typed `Authorizer` (`profile.view`,
  `users.manage`, collection/resource user abilities) under `"authz"`, and
  mounts authorizer context plus session loading → optional session guard
  (Principal/user) → `hex/web/csrf` → route guards. `/login`/`/logout` run
  optional auth and `/me` requires auth. Global CSRF middleware exempts safe
  methods and bearer requests, sets the optional `__Host-XSRF-TOKEN` cookie on
  rendered pages, and rotates/clears the token through the session hooks.
- `app/controller/auth.go` — `POST /login`, `POST /logout`, and `GET /me`
  only (no self-registration, change-password, or reset UI). Responses return
  only `id` and `email`; password hashes and role claims never appear.
- `config/auth.toml` — the selected `guard`/`provider` plus throttle
  settings, with the framework auth/session/crypt config defaults wired into
  `app/provider/config.go`.
- `app/command/user/create.go` — `myapp user create --email ...`, reading the
  password from stdin / `--password-stdin` or a hidden prompt and hashing it
  with `hex/hash`. The password is never accepted as an argument or flag.
- `app/command/root.go` — mounts the user command and
  `cryptprovider.KeyCommand()`, giving the app `myapp key generate`. The
  generated crypt provider allows booting before the first key exists; code
  that resolves `"crypt"` gets `crypt.ErrMissingKey` until `HEX_APP_KEY` is
  set.

Guard selection:

| Flag | Behaviour |
|---|---|
| `--guard session` (default) | Cookie sessions + password login. Requires a database for the generated SQL user repository; `hex/session` uses the SQL store when a database is configured and the local file store otherwise. |
| `--guard basic` | Stateless HTTP Basic over the generated SQL user repository. Requires a database. |
| `--guard file` | HTTP Basic backed by `config/users.htpasswd` (generated 0600 with an Argon2id entry; the generator prints the one-time password). Works without a database, using the local file session store. `user create` appends Argon2id entries to the htpasswd file. |

Default auth carries no roles column and generates no `user_roles` table; the
removed `--roles` simple-claim flag is not coming back. Custom providers/IdPs
map non-RBAC roles into `Principal.Roles` (code-as-policy with
`auth.AnyRole`/`AllRoles`). `hex init --auth --rbac` / `hex make auth --rbac`
(requires a database) opts into managed RBAC: a neutral `authz_rules`
migration from `hex/policy/sql` (no `casbin_rule`/`ptype`/`v0..v5` schema),
`app/provider/rbac.go` wiring `hex/auth/rbac/provider` before `provider.Auth()`,
`[rbac]` settings (`auth.rbac.enabled`/`dialect`) in `config/auth.toml`, Option
A RBAC `Authorizer` helpers with Go ownership checks, and `myapp rbac
assign/remove/grant/revoke/list` commands persisted through `authz_rules`.
Enabling RBAC makes it the single role source and replaces custom role claims;
migrate existing claims explicitly ([[Manage roles with RBAC]]).

Run the generated app:

```bash
hex init myapp --auth --yes            # or: hex make auth in an existing web app
cd myapp
go mod tidy
go run . key generate --write .env     # if using hex/crypt elsewhere; boot works without a key
# Local plain-HTTP development only: HEX_SESSION_COOKIE_SECURE=false (and for
# --guard basic/file, HEX_AUTH_BASIC_ALLOW_PLAIN_HTTP=true).
printf 'secret\n' | go run . user create --email alice@example.com --password-stdin
go run . serve
```

Mutation routes (`/login` and `/logout`) run behind `hex/web/csrf`. Generated
frontend layouts render `<meta name="csrf-token" content="{{ csrfToken }}">`
(or `meta(name="csrf-token" content=csrfToken())` in Pug), and generated
login/logout forms include the hidden `_csrf` field via `{{ csrfField }}` /
`!= csrfField()`; `hex/view/provider` injects both helpers for gotmpl and
Pug/Jade templates and returns safe empty values without session middleware.
The generated JS/TS frontend helper (`web/resources/js/csrf.js|ts`) reads the
meta token or optional `__Host-XSRF-TOKEN` cookie and adds `X-CSRF-Token` or
`X-XSRF-TOKEN` to mutating HTMX `configRequest` and `csrfFetch`/`apiFetch`
requests while leaving safe and bearer requests alone; tokens are never
embedded in static assets or logged. See [[CSRF]] for the full contract. To
replace the generated user store with an existing database, API, or IdP,
implement `auth.UserProvider[T]`/`auth.PasswordProvider[T]` and swap the
`authprovider.Provider[user.User]` wiring in `app/provider/auth.go` for your
provider or a Boot-time `Factory`; `hex/auth` and the guards are unchanged.

## Security checklist

- Keep principals cheap: ID, kind, role claims, and non-secret attributes. Load
  application user records once through the provider.
- Use `auth.Require`/`auth.Check` core errors and canonical `Deny` metadata; do
  not leak policy reasons, roles, or resource fields in 403 payloads.
- Declare public actions explicitly with `auth.Allow()`; missing abilities deny.
- Load resources before ownership checks (404 before 403) with
  `authhttp.Can`/controllers and do not fetch resources inside the model
  dispatcher for ownership policy; `modelauthz.Policy` defers defined resource
  abilities so route guards and controllers are not double-checked.
- Return generic invalid-credential errors from password providers; never log
  `auth.Credentials` password values. Never include session IDs, hashes, or
  Basic credentials in errors or logs.
- Keep cookie sessions on `hex/session/http` + `hex/auth/http` with CSRF
  protection on login/logout and other mutations; rotate on login, destroy on
  logout, and let the CSRF hooks rotate/clear tokens.
- Require HTTPS for HTTP Basic (or supply a trusted-proxy `IsTLS`); use htpasswd
  files with 0600/0400 permissions and Argon2id hashes for new entries.
- Keep the default login throttle enabled in production; do not expose whether
  an account exists in throttled or invalid-credential responses.
- Never add a global mutable authorizer or `AuthRoles()` interface; install a
  built `Authorizer` in context and use provider role/attribute claims.
- Resource abilities are deferred by the model dispatcher; restrict
  `Options.Actions`/`WithoutCRUD` on Lua, MCP, or CLI projections that cannot
  load resources and enforce ownership in custom handlers.

For the full threat model, trust boundaries, residual risks, and deferred
features, see [[Threat model and security checklist]]. For managed RBAC, see
[[Manage roles with RBAC]] and [[RBAC management]].
