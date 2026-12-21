---
id: doc-16
title: Auth, sessions, guards, and typed authorization
type: specification
created_date: '2026-12-17T21:30:00Z'
---
# Auth, sessions, guards, and typed authorization

**Status:** implemented (ADR-0037; TASK-224–237, milestones m-20/m-21 complete). `hex/auth`, `hex/session`, `hex/crypt`, `hex/auth/rbac`, `hex/policy/sql` ship. This document is the historical design record.

**Date:** 2026-12-17

**Related:** [ADR-0037](../../../../docs/adr/0037-auth-sessions-guards-and-typed-authorization.md),
decision-30 (accepted auth direction; supersedes decision-24),
[doc-15](../error-model/doc-15%20-%20Error-model-and-boundary-handling.md),
[doc-13](../model-and-operation-architecture/doc-13%20-%20Model-and-operation-architecture.md),
ADR-0011 (`hex/policy`/Casbin), ADR-0023 (frontend generator scaffolding),
decision-6 (trusted Lua), decision-11 (hex embeds nothing), decision-20 (actors,
proposed).

---

## 1. Thesis

Hex ships an opinionated, secure default auth experience **without owning the
application's users or hiding generated code**:

- App owns `domain/user`, user schema/repository, registration/password-reset
  policy, roles source, and login UI.
- Hex owns guards, sessions, user/password provider ports, principal context,
  typed authorization abilities/policies, middleware, CSRF, key management, and
  canonical errors.
- Default auth is **session + password** for browsers, with **HTTP Basic** and
  **file (htpasswd)** providers for demos/local/testing and quick authorization
  proof. The file provider accepts `fs.FS`/path or bytes/string sources, so
  tests/demos need no separate memory provider.
- Generated auth scaffolding (`hex init --auth`, `hex make auth`) produces
  app-owned model/repository/migration/provider/config/login/logout/me code plus
  an app `user create` CLI command. Self-registration, change-password UI, and
  forgot/reset flows are deferred. Custom apps skip the generator and implement
  the provider interfaces.

Security defaults are fail-closed where authorization is enabled, but authz
stays opt-in in the application composition. No HRN, no framework-owned user
table/ORM, no global mutable auth facade, no mandatory Casbin dependency.

## 2. Reuse and component boundaries

Security work must reuse the framework rather than recreate it:

| Need | Reuse | Boundary |
|---|---|---|
| Password hashing/salts | `hex/hash` Argon2id | Salts are internal; never configure/expose/manage them |
| IDs/tokens | `hex/id` + `crypto/rand` | Opaque session IDs, CSRF tokens, API keys/reset tokens later |
| Validation | `hex/validate` | Login/profile/credentials validation; canonical field errors |
| Rate limiting | `hex/ratelimit` | Login throttling/security endpoints; not auth core |
| Storage/migrations | `hex/db` + raw SQL migration generator | SQL users/sessions adapters; migrations stay plain SQL |
| Config/provider lifecycle | `hex/config`, `hex/provider`, `hex/container` | Provider Register/Boot/Shutdown; no Make in Register |
| HTTP server/CORS/errors | `hex/web`, `hex/web/provider`, shared error boundary | CSRF/session/auth middleware are Echo adapters; core auth stays transport-free |
| Errors/reporting | `hex/errors`, `hex/log`, `hex/telemetry` | 401/403/CSRF/internal canonical errors; one boundary report |
| Domain model | `hex/model` + `hex/model/provider` + generators | Generated `User` is a model with auth-safe visibility/defaults |
| Generator engine | `cmd/hex/domain/generator`, blueprints/markers | No second generator engine; new auth blueprint/commands only |
| Policy engine | `hex/policy` (Casbin) — optional later | Only behind optional RBAC adapter; no Casbin in core auth |
| Lua | existing descriptor/stub/catalogue if/when a module is exposed | No auth/crypto module in first slice; Lua trusted per decision-6 |

Core package rules remain: `hex/auth`, `hex/session`, and `hex/crypt` cores do
not import `web`, `model`, `lua`, `provider` glue, `config`, or transports.
Transport/HTTP/provider glue lives in adapter/provider subpackages.

## 3. Package layout

```text
hex/auth/                  transport-free core
  Principal, Kind, context helpers
  UserProvider[T], PasswordProvider[T], Credentials
  Guard/Authorizer interfaces, Abilities[T], named abilities
  Check/Allows/User/PrincipalFrom helpers, system/anonymous, Deny/403

hex/auth/provider/         lifecycle/config/CLI glue and wiring
hex/auth/http/             Echo authentication middleware and route guards
hex/auth/basic/            HTTP Basic guard (TLS-only; 401 + WWW-Authenticate)
hex/auth/file/             htpasswd-compatible UserProvider/PasswordProvider (fs.FS/path/bytes/string)
hex/auth/rbac/             optional later RBAC/Casbin adapter + SQL adapter

hex/session/               transport-free session manager/store interfaces
hex/session/file/          local/demo file session driver
hex/session/sql/           DB-backed driver over hex/db
hex/session/http/          Echo cookie/session middleware
hex/web/csrf/              CSRF middleware + token helpers (session-bound)

hex/crypt/                 AEAD keyring + encrypt/decrypt helpers
hex/crypt/provider/        env/config keyring wiring + `key generate` command
```

Exact subpackage names may settle during implementation, but core/adapter
boundaries are fixed: no transport imports in cores, no provider/container
imports in cores, no duplicated hashing/session/crypto/validation internals.

## 4. Identity: Principal and application user

### 4.1 Two layers

1. **`auth.Principal`** — framework identity in context, always cheap:
   `ID`, `Kind` (`user|service|system|anonymous`), `Roles []string`,
   `Attributes map[string]any`. Policies, middleware, audit/log/telemetry use
   the principal; no DB query needed.
2. **Application user `*T`** — the app's typed user record, loaded once per
   request by the guard/provider; accessed via `auth.User[domain.User](ctx)` or
   generated `CurrentUser(ctx)`. No `AuthRoles()` method on an auth user
   interface; providers map app data/claims into `(user, principal)`.

`auth.PrincipalFrom(ctx)` returns the principal; `auth.User[T](ctx)` returns
the loaded app user when the guard/provider supplies one. System/CLI/REPL
principals may have no app user; `PrincipalFrom` and authorization still work.

### 4.2 Provider ports

```go
type UserProvider[T any] interface {
    FindByID(ctx context.Context, id string) (*T, Principal, error)
}

type PasswordProvider[T any] interface {
    Authenticate(ctx context.Context, identifier, password string) (*T, Principal, error)
    SetPasswordHash(ctx context.Context, userID, hash string) error
}
```

- Password-capable providers implement both; session guard uses `FindByID`;
  `auth.Attempt` requires `PasswordProvider`. JWT/API-key/OAuth providers can
  implement only `UserProvider` (or map claims directly) — no dummy password
  methods.
- Generated SQL, file/htpasswd (including `fs.FS`/path and bytes/string/reader
  sources), and basic-auth providers implement `PasswordProvider`; password
  verification uses `hex/hash` (Argon2id).
- Do not reveal whether an account exists: invalid credentials return a
  canonical generic `unauthorized`. Login throttling is **on by default** via
  `hex/ratelimit` (per-IP + identifier keys, canonical `rate_limited`/generic
  401 behavior, configurable limits); no auth-core dependency on ratelimit.

## 5. Typed Authorization

- No HRN/resource registry/resolvers in core. Authorization is typed Go:

```go
auth.CollectionAbilities[Widget]{
    "viewAny": auth.AnyRole("admin", "editor"),
    "create":  auth.Authenticated(),
}

auth.ResourceAbilities[Widget]{
    "view":    func(ctx context.Context, p auth.Principal, w *Widget) error { ... },
    "update":  ...,
    "publish": ...,
}
```

- **Collection abilities** (`viewAny`/`create`) receive no resource and cover
  `index`/`store` (and other collection-level actions). **Resource abilities**
  (`view`/`update`/`delete`/custom) receive the loaded `*T`. No nil-resource
  callbacks or reflection magic required.

- Model action mapping by convention: `index→viewAny`, `show→view`,
  `store→create`, `update→update`, `destroy→delete`; custom actions map by
  action name. Missing ability = deny when authorization is enabled.
- Named abilities for standalone actions: `auth.Define("reports.export", fn)`;
  `auth.Allow(ctx, "reports.export")` / `auth.Check(ctx, "reports.export")`.
- Helpers:
  - `auth.PrincipalFrom(ctx)`, `auth.User[T](ctx)` / generated `CurrentUser(ctx)`
  - `auth.Check(ctx, ability, resource) error` → nil/401/403 canonical error
  - `auth.Allows(ctx, ability, resource) bool` for views/conditional UI
  - `auth.Can("publish", widgetFromParam)` route middleware
  - `auth.Require()` authentication middleware
  - `auth.Deny(action, resource)` → canonical `forbidden` with safe attrs
- 401 vs 403: missing/invalid credentials → `unauthorized`; authenticated but
  denied → `forbidden`. Load the resource before ownership authorization so
  missing → 404 and denied → 403.
- Resource-loading controllers or `auth.Can("update", loader)` middleware load
  the model first, authorize the instance (missing → 404, denied → 403), then
  act. The model dispatcher does **not** fetch resources for ownership policy;
  its policy seam covers collection/metadata rules or explicit `auth.Check`.
  Generated CRUD controllers/route guards use the resource-loading path; avoid
  double authorization/contradictory decisions.
- No app user type in authz core: policies receive `Principal` and resource
  pointers; policies needing app record details use principal attrs or
  capture the app repository.

## 6. Roles and optional managed RBAC

### 6.1 Default auth has no roles schema

Default auth mirrors Laravel core: **no generated `user.roles` column, no
`user_roles` table, no `--roles` simple-claim flag**. Roles are an application
identity concern: a custom `UserProvider` (or IdP/JWT claims) maps roles into
`auth.Principal.Roles`, and typed Go policies use `auth.AnyRole`/`AllRoles` or
ownership checks — code-as-policy by default. Applications that want simple
roles add their own column/claim or provider mapping; no half-RBAC schema is
generated by `hex init --auth`/`make auth`.

### 6.2 Optional RBAC is the `--rbac` managed path

`hex init --auth --rbac` / `hex make auth --rbac` (exact standalone generator
name settled in taskout) opts into the managed RBAC system instead of the
simple-claim path:

- **`hex/auth/rbac`** over the existing **`hex/policy`** wrapper (Casbin
  remains the engine; no duplicate wrapper/DSL):
  - `Service` exposes `AssignRole`, `RemoveRole`, `Grant`, `Revoke`, `Roles`,
    `Permissions`, `Allows`, `Authorize` with canonical `forbidden` errors;
  - roles/permissions are resource/action pairs (for example
    `role:editor` → `widget` / `publish`), with explicit wildcard/effect rules;
  - role claims can enrich `Principal.Roles` when RBAC is enabled;
  - optional generated app CLI commands manage roles/permissions (`rbac
    assign/grant/revoke/list`) so no SQL editing is required.
- **Neutral storage, no vendor prefix:** `hex/policy/sql` owns a generic
  `authz_rules` table migration over `hex/db`:
  - columns `kind` (`grant` | `role`), `subject`, `object`, `action`, `effect`;
  - Casbin's `p`/`g` rows are an internal adapter mapping; the schema does not
    use `casbin_rule`/`ptype`/`v0..v5` names, so the engine can be replaced
    under `hex/policy` without app migrations being Casbin-shaped;
  - SQLite/Postgres-compatible adapter with transaction-safe
    load/save/add/remove/filtered-remove and reload support.
- **Option A enforcement (locked):** typed `auth.Authorizer` /
  `CollectionAbilities[T]` / `ResourceAbilities[T]` remain the single
  authorization spine; ownership/tenant/domain checks stay typed Go.
  RBAC answers role/permission questions inside abilities through helpers
  (`rbac.Authorize(ctx, p, "widget", "publish")` / `rbac.Require(...)`), and
  may enrich `Principal.Roles`. RBAC never replaces or bypasses
  `auth.Authorizer`, and there is no duplicate role store.
- **One role source when enabled:** Casbin/RBAC owns roles/permissions;
  generated `User` has no `roles` column and `--roles` is gone. Enabling RBAC
  on an existing app migrates/imports any custom app claims explicitly; do
  not edit two role sources.
- No Casbin dependency in `hex/auth` core; RBAC is an optional adapter/provider
  slice. `hex/policy` stays the Casbin wrapper and may be used independently.

### 6.3 Deferred RBAC work (tracked in the deferred section)

Role hierarchy/ABAC expressions, tenant-scoped roles, list/query filtering and
field-level policy, policy caching/distributed invalidation, admin HTTP UI,
Lua/REPL RBAC module, CLI management polish, MCP/actor/queue principal
propagation, and automatic security audit events are deferred; see §13.

## 7. Sessions and cookies

- `hex/session` core owns server-side session data and store interfaces.
- Server-side opaque random session ID in cookie; defaults:
  `HttpOnly`, `Secure` (production/HTTPS), `SameSite=Lax`, path `/`, scoped
  name (`__Host-` prefix where feasible); rotation on login, invalidation on
  logout.
- Drivers:
  - **SQL** over `hex/db` when a database is configured (generated sessions
    migration/table; expires/GC);
  - **file** for local/demo apps without a DB (`data/sessions/` default,
    secure permissions, GC);
  - tests use the file store in `t.TempDir()` or a test-local `Store`
    implementation (no shipped memory driver);
  - Redis/other drivers later via the same store interface.
- Session middleware in `hex/session/http` loads/saves cookie data; core
  session does not import Echo/web.
- Session data values size/encoding bounded; no secrets/tokens in logs.

## 8. CSRF, CORS, and HTTP security boundaries

- `hex/web/csrf` middleware protects cookie-authenticated mutating methods
  (`POST/PUT/PATCH/DELETE`); safe methods/HEAD/OPTIONS exempt. Bearer-token API
  routes do not need CSRF; never accept cookie auth without CSRF on mutating
  requests.
- Token scheme: **Laravel hybrid** with the server-side session token as the
  canonical source. The session-bound token generated with `crypto/rand` is
  rendered via `csrfToken()` / `csrfField()` (meta tag + hidden `_csrf` field)
  and accepted via `X-CSRF-Token`. Optionally set a JS-readable
  `__Host-XSRF-TOKEN` cookie (`Secure`, `Path=/`, SameSite matching the session)
  and accept `X-XSRF-TOKEN` for axios/Laravel-style clients; all values are
  compared against the same session token, so cookie-only trust is never used.
  Rotate on login/logout; canonical `csrf.invalid` error mapped 403/419 by
  `web.ErrorMapping`. Same-origin defaults to `SameSite=Lax`; cross-origin SPA
  cookie use requires `SameSite=None; Secure` + explicit CORS credentials + CSRF
  header.
- `hex/web` CORS remains existing opt-in config: explicit origins with
  credentials; never `*` + credentials; not auth; preflight short-circuits
  before auth/CSRF.
- Middleware order:
  `recover → request ID/log → security headers → CORS/preflight → session load
  → auth guard/principal+user → CSRF → authz guards → handler`.
- Security headers baseline (HSTS when HTTPS/proxy, CSP configurable,
  `X-Content-Type-Options`, `Referrer-Policy`, frame policy) live in web
  middleware/config; no secret/header logging.

## 9. Basic and file providers

- **Basic auth guard** (`hex/auth/basic`): HTTP Basic credentials verified via
  `PasswordProvider`; sets principal per request; canonical 401 +
  `WWW-Authenticate: Basic realm=...`; no session/CSRF; warn/TLS required in
  docs; useful for demos/internal APIs.
- **File provider** (`hex/auth/file`): standard **htpasswd-compatible** lines
  `user:hash`, loaded from a caller-provided `fs.FS`/path or from bytes/string/
  `io.Reader` (Go-library style); supports **Argon2id PHC** (via `hex/hash`) and
  **bcrypt** (existing `golang.org/x/crypto/bcrypt`, no new module) for
  compatibility with standard htpasswd tooling. Generated files use Argon2id;
  bcrypt entries are read/verified normally. Comments/blank lines ignored; no
  plaintext passwords; file permissions documented. Tests use strings/`fstest.MapFS`
  and generated demos emit `users.htpasswd`; no separate memory provider.
  Implements `UserProvider` + `PasswordProvider`.

## 10. User model and auth generator

- Generated `User` is a real **`hex/model`** (reuses model definition, tags,
  catalog, migration generator) but **auth-safe by default**:
  - `password_hash` persisted but hidden from every public projection
    (`httpx:"-" lua:"-" cli:"-"` etc.);
  - default CRUD actions/projections **disabled** (no automatic `GET /users`,
    MCP/Lua user CRUD); app may opt into an admin user surface explicitly;
  - generated repository/adapter implements auth queries (`FindByID`,
    `Authenticate`/password lookup) alongside the model repository or via a
    dedicated auth repository over the same DB schema.
- Raw SQL migration reused/emitted once via the model/migration generator; no
  duplicate users table/migration.
- Generators:
  - `hex init --auth` adds auth during project init;
  - `hex make auth` adds auth to an existing app;
  - reuse `cmd/hex` generator service/blueprints/markers; generated app owns
    `domain/user`, infrastructure adapter, `app/provider/auth.go`,
    `config/auth.toml`, login/logout/me handlers/routes, an app `user create`
    CLI command, middleware wiring, sessions migration if DB, generated-app
    `myapp key generate` command mount, and CSRF template snippets when
    web/auth is enabled. No self-registration, change-password, reset UI, or
    roles schema/flag is generated in m-20; optional managed RBAC uses the
    separate `--rbac` path (§6.2).
  - no app-owned auth scripts are embedded by the framework; no framework
    runtime user table; generated init/root templates stay editable.

## 11. Crypto and key management

- `hex/crypt`: AEAD over stdlib AES-256-GCM (no hand-rolled crypto), random
  nonce, versioned key IDs (`v1:base64...`), associated-data context,
  string/bytes/JSON helpers, keyring current/previous keys for rotation;
  canonical errors; no raw key exposure.
- `HEX_APP_KEY` (and optional `HEX_APP_KEY_PREVIOUS`/rotation ring) from
  config/env/secret manager; provider `hex/crypt/provider` parses/validates;
  separate keys for JWT/OAuth later; never log/print keys; redact config/dump.
- `myapp key generate` is a **generated-app command** (provided by
  `hex/crypt/provider` and mounted in the app root, not a global scaffolder
  command). It generates a 32-byte key (base64url), supports explicit `--write`
  to `.env`/secret file without silent overwrite; never accepts plaintext
  secrets in argv for encrypt/decrypt.
- Deferred: CLI encrypt/decrypt helper (stdin-only), env-file encryption,
  `crypt` Lua module (high-level encrypt/decrypt/random only; no key generation),
  JWT/OAuth key/JWKS management.
- Password salts are handled inside `hex/hash`, never separate key material;
  session IDs/CSRF/API keys are random opaque values, not encrypted app data.

## 12. Errors, logging, and audit

- All auth/session/CSRF/crypto failures use canonical `hex/errors`:
  - invalid/missing credentials/session/JWT → `unauthorized` 401;
  - authenticated denied/CSRF invalid → `forbidden`/app-mapped (`csrf.invalid`);
  - validation → invalid/fields; rate limits → `rate_limited`; panics → internal.
- HTTP uses shared `web` problem+json/recovery boundary; Lua gets structured
  error tables; MCP/REPL/BDD project canonical errors; CLI continues bubbling.
- One boundary report via `hex/log`/`hex/telemetry`: stable code/kind attrs,
  request/trace/principal correlation, no secrets/policy details/stacks in
  public payloads; optional `security.denied` audit notification/event.
- Errors remain synchronous; events/queues/actors are not auth enforcement.

## 13. Non-goals / deferred work

Durable non-goals:
- No HRN/resource registry/resolver/HRN parser; no resource identity strings.
- No framework-owned user ORM/table, no auth UI views, no global `Auth::user`
  singleton/facade, no mandatory role/permission schema, no mandatory Casbin.
- No mandatory generated roles schema; default auth is role-free code-as-policy.

Deferred work (capture for later slices, do not silently drop):
- **RBAC/managed authorization:** base managed RBAC landed in m-21
  (`hex/policy/sql`, `hex/auth/rbac`, `hex/auth/rbac/provider`, `--rbac`
  scaffold/CLI): remaining work is RBAC hardening (reload propagation to auth
  guards, generated config/dialect DX, live Postgres adapter tests), admin HTTP
  UI, Lua/REPL RBAC module, ABAC/tenant-scoped roles, list/query filtering and
  field-level policy, role hierarchy edge policy, policy caching/distributed
  invalidation, MCP/actor/queue principal propagation, automatic
  `security.denied` audit events.
- **Authentication/flows:** JWT guard/JWKS, API-key guard, OAuth/OIDC adapters,
  self-registration/change-password UI, password reset/email verification,
  remember-me, 2FA, logout-all/session revocation, distributed login throttle,
  OAuth/identity-provider integration.
- **Security/browser/runtime:** browser auth acceptance smoke test (pinned),
  CORS/CSRF/authority edge-case hardening, trusted-proxy/TLS production
  guidance, env-file encryption, `crypt` Lua module/CLI encrypt-decrypt helper,
  key rotation/re-encryption jobs.
- **Platform/integration:** event-bus hardening, actor runtime/principal
  propagation, distributed session/cache drivers, introspection of auth
  resources/OpenAPI error catalog.
- Trusted Lua policy (decision-6) unchanged; no sandboxing here.

## 14. Security checklist (must be tested)

- Sessions: HttpOnly/Secure/SameSite defaults, rotation on login, logout
  invalidation, fixation resistance, expiry/GC, cookie parse limits.
- CSRF: session token unguessable/session-bound/rotated; hybrid meta/hidden/
  `X-CSRF-Token`/optional `__Host-XSRF-TOKEN` accepted only when equal to the
  session token; reject missing/wrong token on mutating cookie-auth requests
  (including login/logout), exempt safe/bearer routes, no token in logs.
- Auth: generic invalid-credential errors/no enumeration, Argon2id/bcrypt
  verification per file format, constant-time token comparisons, default login
  throttle via `hex/ratelimit`, no plaintext secrets/keys in logs/errors.
- Authz: default deny when enabled, 401 vs 403 vs 404 ordering, resource
  loading before ownership checks, no policy internals in public errors.
- Crypto: keyring rotation/decryption of previous keys, context mismatch
  rejected, random nonces, tamper detection, keys redacted from diagnostics.
- HTTP: CORS never `*` with credentials, preflight skips auth/CSRF safely,
  security headers baseline, trusted-proxy/TLS assumptions documented.

## 15. Taskout (infrastructure first)

Milestone `m-20` — Auth and security foundation. Build shared infrastructure
before guards/scaffolding so auth uses proven bases and does not duplicate
framework packages:

1. **TASK-224 — crypt foundation** — `hex/crypt` AEAD/keyring/context helpers +
   `hex/crypt/provider` env/config keyring + generated-app `key generate`
   command factory.
2. **TASK-225 — session foundation** — `hex/session` core/manager + file/SQL
   drivers + config/provider selection (DB if configured, file otherwise; tests
   use temp-dir file store/test-local Store, no shipped memory driver).
3. **TASK-226 — web security middleware** — session cookie middleware, Laravel
   hybrid CSRF middleware (session token + meta/hidden field/header + optional
   `__Host-XSRF-TOKEN` compatibility), security headers; reuse `web` CORS.
4. **TASK-227 — auth core** — `hex/auth` Principal/context,
   `UserProvider[T]`/`PasswordProvider[T]`, split collection/resource
   abilities/policies/helpers, system/anonymous, canonical 401/403, no
   transport/model/session imports.
5. **TASK-228 — auth guards/providers + login throttle** — session/basic/file
   guards and HTTP auth middleware + auth provider lifecycle/config (file
   provider handles Argon2id+bcrypt and string/bytes/FS test/demo sources; default
   `hex/ratelimit` login throttle).
6. **TASK-229 — authz integration** — split collection/resource model action
   mapping, resource-loading route `Can` guard (404 before 403; dispatcher never
   fetches for ownership), default-deny/ownership conformance, named abilities.
7. **TASK-230 — auth generator + User model** — safe generated `User` model/
   migration/adapter, `init --auth` + `make auth`, login/logout/me + `user create`
   CLI, config/provider/sessions migration, basic/file guard selection flags,
   `myapp key generate` command mount; no self-registration/change-password UI
   or roles flag/schema (optional `--rbac` is a separate later slice).
8. **TASK-231 — CSRF template/JS generator snippets** — gotmpl/Pug meta/hidden
   field + JS/HTMX/fetch header helper (and optional axios/XSRF cookie helper)
   wired when auth/web CSRF is enabled.
9. **TASK-232 — docs + security audit** — auth/security guide/reference, threat
   model/checklist, end-to-end HTTP/session/CSRF/basic/file/crypt/authz tests,
   docs/example gates.

Deferred and intentionally not in m-20: optional RBAC/Casbin + SQL adapter,
JWT/API-key/OAuth adapters, password reset/2FA/remember/email verification,
crypt Lua/CLI encrypt-decrypt/env encryption, list filtering/ABAC/tenancy,
actor/queue propagation.

## 16. Open details for implementation

- Exact generator flags/commands (`init --auth`, `make auth`, `--guard`,
  `--rbac` managed RBAC flag/generator later) and generated file set/login
  response shape (JSON vs HTML).
- Exact provider/guard interface names and `auth.Credentials` shape.
- Session cookie/header/field defaults and CSRF token rotation policy.
- Generated User model tags hiding `password_hash`/roles and disabling default
  actions/projections; how much profile admin surface (if any) is generated.
- RBAC taskout details: `authz_rules` column semantics/role naming, Casbin
  model/wildcard matcher, `hex/auth/rbac` service/CLI API, admin UI/Lua later.
- `.env` writing safety/backup behavior for `myapp key generate`.


## 17. RBAC taskout (milestone `m-21`; docs-only until taskout)

1. **TASK-233 — neutral policy SQL store/adapter** — `hex/policy/sql`
   `authz_rules` migrations + `policy.Adapter` mapping grant/role internally
   to Casbin p/g; no `casbin_*` schema.
2. **TASK-234 — `hex/auth/rbac` core** — RBAC service (AssignRole/RemoveRole/
   Grant/Revoke/Roles/Permissions/Allows/Authorize), Principal role
   enrichment, typed ability helpers honoring Option A (auth.Authorizer stays
   the single enforcement spine; ownership/domain in Go; single role source).
3. **TASK-235 — RBAC provider/auth integration** — lifecycle/config/DB +
   `policy/sql` enforcer, bindings, reload/shutdown, role enrichment with
   session/basic/file guards.
4. **TASK-236 — `--rbac` scaffold and `--roles` removal** — generated
   `authz_rules` migration, `app/provider/rbac.go`/config, typed Authorizer
   examples, app RBAC management CLI; remove superseded `--roles`/`user.roles`
   simple claims; no duplicate roles.
5. **TASK-237 — RBAC docs/security audit** — guide/reference/threat model,
   end-to-end generated RBAC/HTTP/Lua/MCP/CLI/model verification, boundary
   reuse audit, and explicit deferred work capture (§13).

Deferred RBAC/auth work remains listed in §13; no admin HTTP UI/Lua module,
role hierarchy/ABAC/tenant/list-field/caching, JWT/API-key/OAuth, auth flows,
browser auth acceptance tests, crypt extras, actor/queue propagation, or
event-bus hardening are scheduled in `m-21`.


### Deferred auth/security task backlog (future/icebox; not eligible to drive)

- `TASK-241` — RBAC provider hardening follow-ups (reload propagation, generated
  config/dialect DX, live Postgres policy/sql tests)
- `TASK-242` — API-key, JWT/JWKS, and OAuth/OIDC adapters
- `TASK-243` — account lifecycle flows and session hardening
- `TASK-244` — browser acceptance smoke test for generated auth/RBAC
- `TASK-245` — RBAC admin UI, Lua/REPL module, and deferred policy capabilities
- `TASK-246` — crypt extras, env encryption, and rotation jobs
- `TASK-247` — audit events, principal propagation, and event-bus hardening
