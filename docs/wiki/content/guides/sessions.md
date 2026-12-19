---
title: Store server-side sessions
summary: "Wire hex/session into an app, choose the file or SQL store, run the sessions migration, manage session lifecycle and rotation, and test with a temporary file store or test-local Store."
aliases: [sessions guide, session setup, session stores, server-side session guide, session file store, session sql store]
tags: [guides, security, database]
owner: "@jordanbrauer"
verified_until: 2027-06-18
---

# Store server-side sessions

`hex/session` keeps application state on the server behind an opaque random
session ID. This guide wires the session provider, chooses the file or SQL
store, creates and rotates sessions, and tests the lifecycle. The exact API
lives in [[Session]]; configuration layering is in [[Configuration]].

Sessions are not a user store or a cache. Put small JSON-serializable values
(user IDs, flash messages, CSRF tokens) in a session; keep user records and
authorization in your application. HTTP cookie middleware (`hex/session/http`)
and CSRF (`hex/web/csrf`) are separate adapters that consume the cookie
defaults exposed by this provider.

## Wire the provider

Add the provider's embedded defaults to the config sources and register the
session provider after config. When a SQL store is expected, register the
database provider first so its `db` binding is open before session Boot.

```go
func Boot(kernel *hex.App) error {
	return kernel.Register(
		&configprovider.Provider{
			Sources: []fs.FS{
				dbprovider.Configs(),
				sessionprovider.Configs(),
				config.Files,
			},
			EnvMap:     config.Files,
			EnvMapFile: config.EnvMapFile,
		},
		&dbprovider.Provider{},
		&sessionprovider.Provider{},
	)
}
```

`sessionprovider.Provider` binds three container values after Boot:

| Binding | Type |
|---|---|
| `session` | `*session.Manager` |
| `session.store` | `session.Store` |
| `session.config` | `*sessionprovider.Config` |

Resolve the Manager where you manage sessions:

```go
manager, err := container.Make[*session.Manager](kernel, "session")
if err != nil {
	return err
}
```

## Configure the store

The provider contributes `session.toml` and `session.cue` defaults to
`hex/config`:

```toml
driver = "auto"

lifetime = "2h"
idle_timeout = "30m"
gc_interval = "10m"
max_bytes = 4096
max_values = 64

[file]
dir = "data/sessions"

[cookie]
name = "hex_session"
path = "/"
domain = ""
secure = true
http_only = true
same_site = "lax"
```

Store selection runs during Boot:

- **auto** (default) uses the SQL store when the `database` config namespace
  has a driver or DSN and the `db` binding resolves; with no database it uses
  the file store under `data/sessions`.
- **file** forces the local file store for demo or single-host apps.
- **sql** forces the SQL store and fails Boot if the database binding is
  missing.

Settings resolve with direct `HEX_SESSION_*` environment variables first, then
the `session` config namespace (including `env.yaml` bindings), then provider
defaults. For example:

```bash
HEX_SESSION_DRIVER=file
HEX_SESSION_FILE_DIR=/var/lib/myapp/sessions
HEX_SESSION_COOKIE_SECURE=false
```

Set `HEX_SESSION_COOKIE_SECURE=false` only for local plain-HTTP development;
the default is `Secure`, `HttpOnly`, and `SameSite=Lax`.

## Prepare the SQL table

When the database is configured, the provider selects the SQL store but does
not run migrations automatically. Add the raw SQL migration to your
application's migration set. `hex/session/sql` exposes the embedded files:

```go
up, down, err := sessionsql.MigrationSQL(sessionsql.SQLite)
if err != nil {
	return err
}
```

Write `up` into your timestamped `<migration>.up.sql` and `down` into
`<migration>.down.sql`, then let your normal migration command apply it.
Postgres uses the same call with `sessionsql.Postgres`. In tests and tooling
you can apply the table directly:

```go
if err := sessionsql.Migrate(ctx, conn, sessionsql.SQLite); err != nil {
	return err
}
```

The table stores `id_hash` (SHA-256 of the session ID), the encoded payload,
and creation, last-seen, and expiry timestamps. Raw session IDs are never
persisted by either shipped driver.

## Create, load, and rotate a session

Use a Manager to manage the lifecycle. Values are JSON-encoded on save, so use
strings, maps, slices, booleans, numbers, and nil; loaded values use Go's
generic JSON types.

```go
ctx := context.Background()

sess, err := manager.Create(ctx)
if err != nil {
	return err
}

if err := sess.Set("user_id", "42"); err != nil {
	return err
}

if err := manager.Save(ctx, sess); err != nil {
	return err
}

loaded, err := manager.Load(ctx, sess.ID())
if err != nil {
	return err
}

if userID, ok := loaded.Get("user_id"); ok {
	_ = userID
}
```

Expiry has two independent limits:

- `lifetime` (absolute) is fixed when the session is created and never
  extended by activity.
- `idle_timeout` expires an inactive session; each successful `Load` refreshes
  and persists its last-seen time.

Rotate the ID on login or any privilege change so an attacker who fixed a
session ID cannot keep it:

```go
if err := manager.Regenerate(ctx, sess); err != nil {
	return err
}

if err := manager.Save(ctx, sess); err != nil {
	return err
}
```

The old ID is destroyed after the new record is created, so `Load(oldID)`
returns `session.not_found`. On logout, destroy the session; destroying a
missing or already-expired session is not an error:

```go
if err := manager.Destroy(ctx, sess.ID()); err != nil {
	return err
}
```

Expired and corrupt records are removed lazily when loaded. Background GC runs
at `gc_interval` and can also be triggered explicitly:

```go
removed, err := manager.GC(ctx)
if err != nil {
	return err
}
_ = removed
```

Set `gc_interval = "0s"` (or `HEX_SESSION_GC_INTERVAL=0s`) to disable the
background ticker and run GC yourself. Shutdown waits for the ticker to stop.

## Serve sessions over HTTP

`hex/session/http` is the Echo v5 cookie adapter. It loads the cookie session,
exposes it in the request context, saves mutations after the handler, and gives
handlers create/rotate/logout helpers. It uses the provider's resolved cookie
defaults (`Config.Cookie`), which default to `hex_session`, `/`, `Secure`,
`HttpOnly`, and `SameSite=Lax`.

```go
import (
    "github.com/jordanbrauer/hex/session"
    "github.com/jordanbrauer/hex/session/http"
)

sessionMW, err := sessionhttp.New(sessionhttp.Options{
    Manager: manager,
    Cookie:  cfg.Cookie, // *sessionprovider.Config resolved at Boot
})
if err != nil {
    return err
}

srv.Echo().Use(sessionMW.Handler())
```

Handlers use the request context and helpers:

```go
srv.Echo().POST("/login", func(c *echo.Context) error {
    sess, err := sessionhttp.GetOrCreate(c)
    if err != nil {
        return err
    }
    if err := sess.Set("user_id", "42"); err != nil {
        return err
    }
    if _, err := sessionhttp.Regenerate(c); err != nil {
        return err
    }
    return c.Redirect(http.StatusSeeOther, "/")
})

srv.Echo().POST("/logout", func(c *echo.Context) error {
    if err := sessionhttp.Logout(c); err != nil {
        return err
    }
    return c.Redirect(http.StatusSeeOther, "/")
})
```

- `GetOrCreate` creates and persists a session lazily and writes the cookie
  immediately.
- `Regenerate` rotates the session ID through `Manager.Regenerate` (old ID
  destroyed, values preserved), writes the new cookie immediately, and runs
  lifecycle hooks. Call it on login/privilege changes.
- `Save` persists immediately; the middleware also saves after a successful
  handler.
- `Logout`/`Destroy` destroy the session and expire the cookie immediately.
- `FromContext` returns the active session; `CookieConfigFromContext` exposes
  the normalized cookie config to adjacent adapters.

Missing, malformed, expired, or corrupt cookies are cleared and treated as
anonymous. Duplicate session cookies, oversized Cookie headers/values, too many
cookies, and store/save failures return canonical `session.http.*` /
`session.*` errors. The limits default to 8192 header bytes, 256 value bytes,
and 64 cookies and are configurable through `sessionhttp.Options`. The cookie
carries only the opaque ID; drivers store a SHA-256 hash of the ID at rest.
`session.CookieConfig.Validate` also accepts a `__Host-` cookie name (for
example `__Host-hex_session`) when `Secure` is on, `Path` is `/`, and `Domain`
is empty.

## Wire CSRF protection

`hex/web/csrf` protects cookie-authenticated mutating requests (including
`POST /login` and `POST /logout`) with a session-bound canonical token.
Install it after the session middleware:

```go
import "github.com/jordanbrauer/hex/web/csrf"

csrfMW, err := csrf.New(csrf.Options{XSRFCookie: true})
if err != nil {
    return err
}

srv.Echo().Use(sessionMW.Handler(), csrfMW.Handler())
```

Render `csrf.Token(c)` in a meta tag and `csrf.Field(c)` inside forms, or use
the `csrfToken`/`csrfField` template funcs that `hex/view/provider` injects for
gotmpl and Pug/Jade layouts and forms (both are empty/no-op without session
middleware). Mutating requests send the token as `X-CSRF-Token` or the hidden
`_csrf` field; axios style clients may read the optional `__Host-XSRF-TOKEN`
cookie and send `X-XSRF-TOKEN`. Every value is compared against the server-side session token;
the cookie alone is never trusted. Safe methods and bearer requests without an
active session are exempt; a request with an active session cookie must still
present a token so cookie auth never skips CSRF. Failures return canonical
`csrf.invalid` (403 by default; map with
`csrf.ErrorMapping(419)` for 419 Page Expired). Tokens rotate automatically when
the session ID rotates on login and are cleared on logout. See [[CSRF]] for the
full contract.

The recommended middleware order is
`panic recovery → request ID/logger → security headers → CORS/preflight →
session → auth guard → CSRF → authz → handler`.

## Authenticate through the session guard

`hex/auth/http` builds on this session stack. Its `SessionGuard` loads the
session user ID, resolves Principal + typed user through `auth.UserProvider`,
rotates the session on `Attempt`/`Login`, and destroys it on `Logout`. Because
it uses `sessionhttp.GetOrCreate`/`Regenerate`/`Logout`, the CSRF middleware's
request-scoped hooks rotate the CSRF token on login and clear it (including the
optional XSRF cookie) on logout automatically:

```go
guard, err := authhttp.NewSessionGuard(authhttp.SessionOptions[domain.User]{
	Provider:  userProvider,
	Passwords: userProvider,
})
if err != nil {
	return err
}

srv.Echo().Use(sessionMW.Handler())
srv.Echo().POST("/login", loginHandler, guard.Optional(), csrfMW.Handler())
srv.Echo().POST("/logout", logoutHandler, guard.Optional(), csrfMW.Handler())
srv.Echo().GET("/private", privateHandler, guard.Require(), csrfMW.Handler())
```

`Require()` returns canonical unauthorized (401) when no authenticated session
is present; authorization (403) remains the job of `hex/auth` policies. Invalid
credentials use the generic `auth.ErrInvalidCredentials` error, and stale
sessions whose user no longer resolves are destroyed and their cookie cleared.
See [[Authorize requests with auth]] for login throttle, HTTP Basic, htpasswd,
and provider wiring.

## Test sessions without a database

Hex intentionally ships no memory session driver. Use the file store in
`t.TempDir()` with an injected clock, or write a small test-local `Store` when
you want to simulate corrupt data or backend failures.

```go
func TestSessionLifecycle(t *testing.T) {
	store, err := file.New(file.Options{Dir: filepath.Join(t.TempDir(), "sessions")})
	if err != nil {
		t.Fatalf("file.New: %v", err)
	}

	manager, err := session.New(store, session.Options{Lifetime: time.Hour})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	ctx := context.Background()

	sess, err := manager.Create(ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := sess.Set("user_id", "42"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := manager.Save(ctx, sess); err != nil {
		t.Fatalf("Save: %v", err)
	}
}
```

Pass `session.Options{Clock: func() time.Time { return now }}` to advance time
deterministically instead of sleeping in expiry tests. A test-local `Store`
only needs `Create`, `Load`, `Save`, `Destroy`, and `GC`; keep it in the test
package, never in application code.

## Security checklist

- Session IDs are 256-bit opaque random values; validate them before use and
  never accept path-like input.
- Rotate with `Regenerate` on login and destroy on logout; the old ID must stop
  loading immediately.
- Keep cookie defaults `Secure`, `HttpOnly`, and `SameSite=Lax`; `SameSite=None`
  requires `Secure`.
- Keep session payloads small and within `max_bytes`/`max_values`; do not store
  passwords, raw keys, or large objects.
- Treat any session error as unauthenticated at the HTTP boundary; do not
  leak whether a session was missing, expired, or corrupt to clients.
- Use the SQL store when more than one application instance must share
  sessions; the file store is single-host.

See [[Threat model and security checklist]] for the full session, CSRF, and
auth threat analysis and checklist.
