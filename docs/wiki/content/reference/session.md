---
title: Session
summary: "Transport-free server-side sessions: opaque crypto-random IDs, bounded JSON values, absolute and idle expiry, rotation, the Store contract, file and SQL drivers, and the session provider's config and lifecycle."
aliases: [session, hex/session, sessions, session store, session/file, session/sql, session/provider, session rotation, session gc, session cookie config, server-side sessions]
tags: [reference, security]
verified_until: 2027-06-18
infobox:
  package: "`hex/session`"
  subpackages: "`hex/session/file`, `hex/session/sql`, `hex/session/http`, `hex/session/provider`"
  provider: "`hex/session/provider`"
  config: "`session.*`, `HEX_SESSION_*` ([[Configuration]])"
  related: "[[Configuration]], [[Providers]], [[Container]], [[Database]], [[Errors]], [[CSRF]]"
---

# Session

`hex/session` manages server-side session state without tying the core to
HTTP or a persistence backend. The core owns opaque crypto-random identifiers,
bounded JSON values, absolute and idle expiry, ID rotation, and the `Store`
contract. `hex/session/file` stores sessions as secure local files,
`hex/session/sql` stores them in SQLite or Postgres over `hex/db`,
`hex/session/http` is the Echo v5 cookie/session middleware adapter, and
`hex/session/provider` resolves configuration and selects the store during
Boot.

The core imports only the standard library and `hex/errors`. It does not
import Echo, `hex/web`, authentication, configuration, providers, or a
database driver. Cookie middleware lives in `hex/session/http`, CSRF in
`hex/web/csrf`, and guards in `hex/auth`; `hex/session/provider` carries the
shared cookie defaults they consume.

## When to use it

- Keep small server-side state between requests (user ID, flash data, CSRF
  token) without embedding it in a client-side cookie.
- Start local or demo apps with the file store under `data/sessions`, then use
  the SQL store automatically when a database is configured.
- Rotate a session ID on login or privilege change with `Manager.Regenerate`,
  and destroy sessions on logout.
- Test session behaviour with the file store in `t.TempDir()` or a test-local
  `Store`. Hex deliberately ships no memory session driver.

Do not use `hex/session` as a general key-value cache (that is [[Cache]]), as a
password or user store (that is application-owned), or as a place to persist
large payloads: session data is bounded and JSON-encoded.

## The mental model

```text
Manager ──► Store (file | sql | custom)
   │             │
   │             └── Record{ID (hashed at rest), opaque Data, CreatedAt, LastSeenAt, ExpiresAt}
   │
   ├── Create   → NewID() (32 random bytes, base64url) → Store.Create
   ├── Load     → Store.Load → expiry check → decode → refresh idle deadline
   ├── Save     → validate bounds → encode JSON → Store.Save
   ├── Regenerate → Store.Create(new ID) → Store.Destroy(old ID)
   ├── Destroy  → Store.Destroy (missing is a no-op)
   └── GC       → Store.GC(now, idleTimeout) → expired/corrupt entries removed
```

- **IDs are opaque bearer secrets.** `session.NewID` reads 32 bytes from
  `crypto/rand` and encodes 43 unpadded base64url characters. `ValidateID`
  rejects anything else, including path-like input. The shipped drivers store
  only a SHA-256 hash of the ID (file name or `id_hash` column), never the raw
  value.
- **Values are JSON.** `Session.Set` requires a non-empty key of at most 128
  bytes and a JSON-serializable value. On `Save`, encoded values (version
  envelope plus map) must fit `MaxBytes` (default 4096) and `MaxValues`
  (default 64). Loaded values use Go's generic JSON types: `map[string]any`,
  `[]any`, `string`, `bool`, `float64`, and `nil`.
- **Absolute expiry is fixed at creation.** `Lifetime` (default 2h) sets
  `ExpiresAt` once; saves never extend it.
- **Idle expiry refreshes on activity.** A successful `Load` updates
  `LastSeenAt` and persists the touch. `IdleTimeout` (default 30m) expires a
  session when `now >= LastSeenAt + IdleTimeout`. A record at either boundary
  is expired.
- **Expired and corrupt sessions fail closed.** `Load` deletes expired or
  corrupt records before returning `ErrExpired` or `ErrCorrupt`. `Save` on an
  expired session destroys it and returns `ErrExpired`.
- **Rotation invalidates the old ID.** `Regenerate` creates the new record
  before destroying the old one and rolls the new record back if destroying the
  old ID fails, so a failure leaves the old ID valid rather than creating two
  live IDs.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `NewID` | `func NewID() (string, error)` | Fresh 256-bit opaque ID, 43 base64url chars. |
| `ValidateID` | `func ValidateID(id string) error` | Rejects malformed IDs with `ErrInvalidID`. |
| `Record` | `type Record struct` | Persistence-neutral payload: `ID`, `Data`, timestamps. |
| `Record.Expired` | `func (r Record) Expired(now time.Time, idleTimeout time.Duration) bool` | Absolute or idle expiry at boundary `now >= expiry`. |
| `Store` | `type Store interface` | `Create`, `Load`, `Save`, `Destroy`, `GC`. Safe for concurrent use. |
| `Options` | `type Options struct` | `Lifetime`, `IdleTimeout`, `MaxBytes`, `MaxValues`, `Clock`. |
| `Manager` | `type Manager struct` | Immutable, concurrency-safe session lifecycle manager. |
| `New` | `func New(store Store, opts Options) (*Manager, error)` | Applies defaults; nil store or negative options return `ErrInvalidConfig`. |
| `Manager.Create` | `func (m *Manager) Create(ctx context.Context) (*Session, error)` | Generates an ID, fixes absolute expiry, persists an empty session. |
| `Manager.Load` | `func (m *Manager) Load(ctx context.Context, id string) (*Session, error)` | Loads, validates expiry, decodes values, touches `LastSeenAt`. |
| `Manager.Save` | `func (m *Manager) Save(ctx context.Context, sess *Session) error` | Validates bounds and persists values; malformed/destroyed sessions fail. |
| `Manager.Regenerate` | `func (m *Manager) Regenerate(ctx context.Context, sess *Session) error` | Rotates ID, preserves values plus `CreatedAt`/`ExpiresAt`, refreshes `LastSeenAt`, and invalidates the old ID. |
| `Manager.Destroy` | `func (m *Manager) Destroy(ctx context.Context, id string) error` | Removes a session; missing is not an error. |
| `Manager.GC` | `func (m *Manager) GC(ctx context.Context) (int, error)` | Sweeps expired records using the manager clock and idle timeout. |
| `Manager.Store` / `Manager.Options` | accessors | Underlying store and normalized options. |
| `Session` | `type Session struct` | Safe for concurrent use; explicit persistence via the manager. |
| `Session.Get` / `Set` / `Delete` / `Clear` | value helpers | `Set` validates key and JSON-serializability. |
| `Session.ID` / `CreatedAt` / `LastSeenAt` / `ExpiresAt` | time/ID accessors | Metadata of the loaded or created session. |
| `Session.Len` / `Values` | collection accessors | `Values` copies generic JSON maps and slices. |
| `CookieConfig` | `type CookieConfig struct` | Transport-neutral cookie defaults for the HTTP adapter. |
| `DefaultCookieConfig` | `func DefaultCookieConfig() CookieConfig` | `hex_session`, `/`, `Secure`, `HTTPOnly`, `SameSite=Lax`. |
| `CookieConfig.Validate` | `func (c CookieConfig) Validate() error` | Rejects bad names, paths, SameSite, insecure `none`, or invalid `__Host-` settings. |

`Options` defaults:

| Field | Default | Meaning |
|---|---|---|
| `Lifetime` | `2h` | Absolute maximum age, fixed at creation. |
| `IdleTimeout` | `30m` | Inactivity deadline, refreshed by `Load`. |
| `MaxBytes` | `4096` | Maximum encoded payload size (version envelope + values). |
| `MaxValues` | `64` | Maximum number of value keys. |
| `Clock` | `time.Now` | Injectable current-time source. |

## Store contract

Every driver implements the same five methods:

- `Create(ctx, record)` persists a new record and returns `ErrExists` on an ID
  collision; it never overwrites.
- `Load(ctx, id)` returns the stored record even when expired, so the manager
  owns expiry policy. Missing returns `ErrNotFound`; malformed data returns
  `ErrCorrupt`.
- `Save(ctx, record)` updates an existing record only; a missing record returns
  `ErrNotFound` instead of reviving a destroyed session.
- `Destroy(ctx, id)` removes a record; a missing record is a success.
- `GC(ctx, now, idleTimeout)` removes absolute-expired records and, when
  `idleTimeout > 0`, idle-expired records; it returns the number removed and
  may also sweep corrupt entries.

Drivers validate IDs with `ValidateID` and must be safe for concurrent use.
`Store.Save` uses last-write-wins semantics for concurrent saves of the same
session.

## Drivers

### File store

`hex/session/file` is the local/demo driver selected when no database is
configured.

| Option | Default | Meaning |
|---|---|---|
| `Dir` | `data/sessions` | Session directory; created with mode `0700`, must not be a symlink. |
| `MaxBytes` | `65536` | Maximum encoded record file size. |

- Files are named `<sha256(id)>.json` and written with mode `0600` using a
  temp file plus atomic link (create) or rename (save).
- Reads reject symlinks, non-regular files, and oversized files; unknown files
  in the directory are ignored by GC.
- GC removes expired and corrupt session files and returns the count.
- File permissions are enforced explicitly (`Chmod`) rather than relying on
  the process umask.
- The file store is single-host. Use the SQL store when multiple application
  instances must share sessions.

```go
store, err := file.New(file.Options{Dir: "data/sessions"})
if err != nil {
    return err
}

manager, err := session.New(store, session.Options{})
```

### SQL store

`hex/session/sql` stores sessions in a `sessions` table over a `*sql.DB`
opened by `hex/db` or bound by `hex/db/provider`. It supports SQLite and
Postgres using goqu dialect queries and stores timestamps as Unix nanoseconds
in `BIGINT` columns.

```sql
CREATE TABLE IF NOT EXISTS sessions (
    id_hash      TEXT PRIMARY KEY NOT NULL,
    data         BLOB NOT NULL,          -- BYTEA on Postgres
    created_at   INTEGER NOT NULL,       -- BIGINT on Postgres
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions (expires_at);
CREATE INDEX IF NOT EXISTS idx_sessions_last_seen_at ON sessions (last_seen_at);
```

The package embeds raw up/down SQL migration files per dialect:

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(db *sql.DB, opts Options) (*Store, error)` | `Options.Dialect` defaults to SQLite. Performs no I/O; migrate first. |
| `ParseDialect` | `func ParseDialect(raw string) (Dialect, error)` | Accepts `sqlite` and `postgres`; empty defaults to SQLite. |
| `MigrationSQL` | `func MigrationSQL(dialect Dialect) (up, down string, err error)` | Returns the embedded raw migration pair for app-owned migrations. |
| `Migrate` | `func Migrate(ctx context.Context, db *sql.DB, dialect Dialect) error` | Executes the idempotent up migration directly (tests and tooling). |

The provider does not run migrations automatically: emit the raw SQL through
the application's migration set (for example with `MigrationSQL`) so schema
ownership stays with the app. `Store` never closes the shared `*sql.DB`.

### No memory driver

Hex does not ship a memory session store. Tests use `hex/session/file` in
`t.TempDir()` or define a small test-local `Store` implementation.

## HTTP cookie middleware

`hex/session/http` (import name `sessionhttp`) is the Echo v5 adapter that
turns the transport-neutral core into request sessions. It reads and writes the
server-side session cookie, loads/saves the session through the Manager, and
exposes helpers for handlers and later auth guards.

```go
mw, err := sessionhttp.New(sessionhttp.Options{
    Manager: manager,
    Cookie:  cfg.Cookie, // or session.DefaultCookieConfig()
})
if err != nil {
    return err
}
srv.Echo().Use(mw.Handler())
```

Cookie defaults come from `session.DefaultCookieConfig()` / the provider's
`Config.Cookie`: name `hex_session`, path `/`, `Secure`, `HttpOnly`,
`SameSite=Lax`, and no Domain. `SameSite=None` requires `Secure`. The
middleware validates the cookie configuration with `session.ErrInvalidConfig`
and writes the cookie with the session's absolute expiry.

| Helper | Signature | Notes |
|---|---|---|
| `New` | `func New(opts Options) (*Middleware, error)` | Validates Manager, cookie config, and limits. |
| `Middleware.Handler` | `func (m *Middleware) Handler() echo.MiddlewareFunc` | Loads the cookie session, exposes it in the request context, and saves active sessions after the handler. |
| `FromContext` | `func FromContext(ctx context.Context) (*session.Session, bool)` | Current request session, if any. |
| `CookieConfigFromContext` | `func CookieConfigFromContext(ctx context.Context) (session.CookieConfig, bool)` | Normalized cookie config for adjacent adapters such as CSRF. |
| `GetOrCreate` | `func GetOrCreate(c *echo.Context) (*session.Session, error)` | Lazily creates and persists a session and writes the cookie immediately. |
| `Regenerate` | `func Regenerate(c *echo.Context) (*session.Session, error)` | Rotates the session ID via `Manager.Regenerate`, writes the new cookie immediately, and runs hooks. Call on login. |
| `Save` | `func Save(c *echo.Context) error` | Persists the active session immediately (the middleware also saves after the handler). |
| `Destroy` / `Logout` | `func Destroy(c *echo.Context) error`, `func Logout(c *echo.Context) error` | Destroys the session, expires the cookie immediately, and runs hooks. |
| `AddRegenerateHook` / `AddDestroyHook` | request-scoped hook registration | Used by CSRF to rotate/clear tokens before a handler commits its response. |

`Options` carries `Cookie`, `MaxCookieHeaderBytes` (default 8192),
`MaxCookieValueBytes` (default 256), `MaxCookies` (default 64), and lifecycle
`Hooks` (`OnCreate`, `OnRegenerate`, `OnDestroy`). Missing, malformed, expired,
corrupt, or removed sessions clear the cookie and continue as an anonymous
request; duplicate session cookies, oversized headers/values, too many cookies,
and store failures return canonical errors under the `session.http.*` namespace.

**ID hashing and rotation behaviour.** The cookie carries only the opaque
session ID. Core session drivers hash the ID with SHA-256 before persisting it
(file name or `id_hash` column), so raw IDs are never stored at rest.
`Regenerate` creates the new record before destroying the old one, preserving
values and absolute expiry while invalidating the old ID immediately; the
middleware writes the new cookie before the handler commits its response. On
logout the session is destroyed and the cookie is expired; the old ID stops
loading immediately.

## Auth session guard integration

`hex/auth/http` (import `authhttp`) is the session authentication guard built
on this adapter. It uses `sessionhttp.FromContext` to load `auth.user_id`,
`GetOrCreate`/`Regenerate` to create or rotate the session on
`Attempt`/`Login`, and `Logout` to destroy it. Because session rotation and
destruction run request-scoped hooks, `hex/web/csrf` automatically rotates its
token on login and clears its token/XSRF cookie on logout. See [[Auth]] and
[[Authorize requests with auth]] for the guard, Basic/file providers, default
login throttle, and provider wiring.

## Provider

`hex/session/provider` contributes embedded defaults, resolves configuration,
selects a store, and owns the Manager lifecycle. Add its defaults to the config
provider:

```go
Sources: []fs.FS{
    sessionprovider.Configs(),
    config.Files,
},
```

```toml
# config/session.toml defaults contributed by hex/session/provider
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

`Configs()` ships `session.toml` and `session.cue`; the CUE schema constrains
types and allowed `driver`/`same_site` values.

| Provider field | Default | Meaning |
|---|---|---|
| `Binding` | `session` | Container key for `*session.Manager`; store/config keys are `<Binding>.store` and `<Binding>.config`. |
| `Namespace` | `session` | Config namespace read for settings. |
| `DBBinding` | `db` | Container key resolved for the SQL store. |
| `DBNamespace` | `database` | Config namespace read for `database.driver`. |
| `Store` | `nil` | Explicit store override; when set, driver selection is skipped. |
| `Clock` | `time.Now` | Optional clock passed to the Manager. |

### Store selection

- `driver = "file"` always builds the file store.
- `driver = "sql"` resolves `DBBinding` and fails Boot if it is missing.
- `driver = "auto"` checks the database namespace (`driver` or `dsn` set). If a
  database is configured it resolves `DBBinding` and uses the SQL store,
  failing closed if the binding is unavailable; otherwise it uses the file
  store.

When a SQL store is expected, register `hex/db/provider` before the session
provider so the `db` binding is opened by the time session Boot resolves it.

### Configuration precedence

Settings resolve in this order:

1. Direct `HEX_SESSION_*` environment variables.
2. The `session` namespace in the `hex/config` store, which already layers the
   application `env.yaml` bindings over TOML defaults.
3. Embedded `session.toml` defaults (or package fallbacks when the provider
   defaults are not mounted).

An explicit `Provider.Store` overrides store construction and selection but
configuration is still resolved and validated.

| Environment variable | Config key | Meaning |
|---|---|---|
| `HEX_SESSION_DRIVER` | `session.driver` | `auto`, `file`, or `sql`. |
| `HEX_SESSION_FILE_DIR` | `session.file.dir` | File store directory. |
| `HEX_SESSION_LIFETIME` | `session.lifetime` | Absolute lifetime duration. |
| `HEX_SESSION_IDLE_TIMEOUT` | `session.idle_timeout` | Idle timeout duration. |
| `HEX_SESSION_GC_INTERVAL` | `session.gc_interval` | Background GC interval; `0s` disables it. |
| `HEX_SESSION_MAX_BYTES` | `session.max_bytes` | Encoded payload byte limit. |
| `HEX_SESSION_MAX_VALUES` | `session.max_values` | Maximum value count. |
| `HEX_SESSION_COOKIE_NAME` | `session.cookie.name` | Session cookie name. |
| `HEX_SESSION_COOKIE_PATH` | `session.cookie.path` | Session cookie path. |
| `HEX_SESSION_COOKIE_DOMAIN` | `session.cookie.domain` | Optional cookie domain. |
| `HEX_SESSION_COOKIE_SECURE` | `session.cookie.secure` | HTTPS-only cookie flag. |
| `HEX_SESSION_COOKIE_HTTP_ONLY` | `session.cookie.http_only` | HttpOnly flag. |
| `HEX_SESSION_COOKIE_SAME_SITE` | `session.cookie.same_site` | `lax`, `strict`, or `none`. |

Invalid drivers, durations, limits, or cookie settings fail Boot with
`session.invalid_config`. `same_site=none` requires `secure=true`.

### Lifecycle and bindings

- **Register** installs lazy singletons for `session` (`*session.Manager`),
  `session.store` (`session.Store`), and `session.config`
  (`*session/provider.Config`). It performs no I/O, starts no goroutines, and
  does not resolve config or the database.
- **Boot** resolves config and the selected store, constructs the Manager,
  binds all three values, and starts a GC ticker when `gc_interval > 0`.
- **Shutdown** cancels and waits for the GC goroutine and releases the
  provider's references. Resolving an unresolved binding before Boot or after
  Shutdown returns `session.not_initialized`.

The resolved `Config.Cookie` carries the secure defaults for the HTTP cookie
session adapter (`hex/session/http`). This package does not implement HTTP
cookie middleware or CSRF tokens itself.

## Errors

All failures use `hex/errors` with stable codes. No error carries a raw session
ID, stored value, or backend credential.

| Error | Code | Kind | When |
|---|---|---|---|
| `ErrNotFound` | `session.not_found` | `not_found` | No record exists for the ID. |
| `ErrExpired` | `session.expired` | `unauthorized` | Absolute lifetime or idle timeout elapsed. |
| `ErrInvalidID` | `session.invalid_id` | `invalid_argument` | ID fails `ValidateID` (including traversal input). |
| `ErrInvalid` | `session.invalid` | `invalid_argument` | Nil session passed to a manager/session method. |
| `ErrInvalidConfig` | `session.invalid_config` | `invalid_argument` | Bad manager options, provider config, or cookie settings. |
| `ErrInvalidKey` | `session.invalid_key` | `invalid_argument` | Empty or overlong value key. |
| `ErrInvalidValue` | `session.invalid_value` | `invalid_argument` | Value is not JSON-serializable. |
| `ErrTooLarge` | `session.too_large` | `invalid_argument` | Encoded payload or record file exceeds the limit. |
| `ErrTooManyValues` | `session.too_many_values` | `invalid_argument` | Value count exceeds `MaxValues`. |
| `ErrCorrupt` | `session.corrupt` | `internal` | Stored record is malformed, wrong version, or not a regular file. |
| `ErrExists` | `session.exists` | `conflict` | `Store.Create` collided with an existing ID. |
| `ErrStore` | `session.store_failed` | `unavailable` | Backend I/O or query failed. |
| `ErrRandom` | `session.random_failed` | `internal` | `crypto/rand` failed generating an ID. |
| provider not ready | `session.not_initialized` | `unavailable` | A session binding was resolved before Boot or after Shutdown. |
| `sessionhttp.ErrCookieTooLarge` | `session.http.cookie_too_large` | `invalid_argument` | Cookie header or session cookie value exceeded the configured limit. |
| `sessionhttp.ErrTooManyCookies` | `session.http.too_many_cookies` | `invalid_argument` | Request carried more cookies than configured. |
| `sessionhttp.ErrInvalidCookie` | `session.http.invalid_cookie` | `invalid_argument` | Duplicate or malformed session cookie. |
| `sessionhttp.ErrNoSession` | `session.http.no_session` | `invalid_argument` | Session helper required an active session but found none. |
| `sessionhttp.ErrMiddlewareMissing` | `session.http.middleware_missing` | `unavailable` | A session helper ran without the session middleware installed. |

## Driver contract suite

`hex/session/sessiontest` is the shared contract suite every `session.Store`
driver must pass. Call `sessiontest.Run` from a black-box test with a factory
that returns a fresh, empty store per call and registers any cleanup:

```go
package myStore_test

import (
	"testing"

	"github.com/jordanbrauer/hex/session"
	"github.com/jordanbrauer/hex/session/sessiontest"
)

func TestMyStore_satisfiesSharedContract(t *testing.T) {
	sessiontest.Run(t, func(t *testing.T) session.Store {
		return mystore.New(t.TempDir())
	})
}
```

The suite covers record create/load/save/destroy, duplicate `ErrExists`,
missing `ErrNotFound`, invalid IDs, GC of expired and idle records, manager
create/save/load/destroy, `Regenerate` rotation, absolute and idle expiry,
value bounds, cookie config validation, `Record.Expired` boundary semantics,
and concurrent store access. Driver-specific checks such as corrupt payloads
and at-rest ID hashing stay in the driver's own tests; `hex/session/file` and
`hex/session/sql` run the shared suite in their own tests.

## Security notes

- IDs carry 256 bits of randomness and are validated before any store access;
  raw IDs are never persisted by the shipped drivers.
- Sessions rotate with `Regenerate` on login or privilege change; the old ID is
  destroyed, defeating session fixation.
- `Destroy` on logout is idempotent; `Save` cannot recreate a destroyed record.
- Expired, corrupt, symlinked, or oversized session data fails closed and is
  removed on access or GC.
- Cookie defaults are `HttpOnly`, `Secure`, `SameSite=Lax`, path `/`; set
  `HEX_SESSION_COOKIE_SECURE=false` only for plain-HTTP local development.
- Never log session IDs or values. Error messages and provider logs include
  only binding/driver/store selection, not session data.

- Tests: `session/sessiontest/sessiontest.go`, `session/file/file_test.go`,
  `session/sql/sql_test.go`, `session/session_test.go`

See [[Store server-side sessions]] for a walkthrough, [[Threat model and security checklist]]
for session/CSRF/auth threats and residual risks, [[Database]] for the `hex/db`
connection and migration setup, and `docs/adr/0037-auth-sessions-guards-and-typed-authorization.md`
for the auth/session direction.
