---
id: doc-16
title: Auth, sessions, guards, and typed authorization
type: specification
created_date: '2026-12-17T21:30:00Z'
---
# Auth, sessions, guards, and typed authorization

**Status:** agreed direction — planning/design. No implementation is included
by this document.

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
  app-owned model/repository/migration/provider/config/login/logout/me code.
  Custom apps skip the generator and implement the provider interfaces.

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
hex/session/memory/        memory driver (tests)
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
  canonical generic `unauthorized`; login throttling can reuse
  `hex/ratelimit` later/optionally.

## 5. Typed Authorization

- No HRN/resource registry/resolvers in core. Authorization is typed Go:

```go
auth.Abilities[Widget]{
    "viewAny": auth.AnyRole("admin", "editor"),
    "view":    func(ctx context.Context, p auth.Principal, w *Widget) error { ... },
    "update":  ...,
    "publish": ...,
}
```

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
- Model dispatcher policy seam remains; ownership/instance rules authorize with
  the loaded model (service/controller or route `auth.Can`), while
  metadata-only rules can run in the dispatcher automatically.
- No app user type in authz core: policies receive `Principal` and resource
  pointers; policies needing app record details use principal attrs or
  capture the app repository.

## 6. Roles and optional RBAC

- **Default auth has no roles schema** (mirroring Laravel core): roles are
  claims from the identity source (`UserProvider` maps a role column,
  `user_roles` app table, IdP/JWT claims, etc. into `Principal.Roles`). No
  `user_roles` table is generated by core auth. Generated `User` model may
  expose a simple app-owned role/claims source without prescribing a global
  RBAC schema.
- **Optional RBAC/Casbin is deferred to its own slice** (`hex/auth/rbac` over
  `hex/policy`):
  - Casbin owns role/permission/assignment rules (`g`/`p`) in its adapter
    (file/FS or a small SQL adapter over `hex/db` with generated migration);
  - exposes `AssignRole/Grant/Revoke/Roles/Can`;
  - typed Go policies still handle ownership/tenant/domain state; simple
    role→permission checks can delegate to RBAC;
  - when RBAC is enabled, Casbin is the single role/permission source; do not
    duplicate roles in `user_roles`;
  - no Casbin dependency in core auth or first auth slice.
- `hex/policy` remains the Casbin wrapper; no policy DSL rewrite.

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
  - **memory** for tests;
  - Redis/other drivers later via the same store interface.
- Session middleware in `hex/session/http` loads/saves cookie data; core
  session does not import Echo/web.
- Session data values size/encoding bounded; no secrets/tokens in logs.

## 8. CSRF, CORS, and HTTP security boundaries

- `hex/web/csrf` middleware protects cookie-authenticated mutating methods
  (`POST/PUT/PATCH/DELETE`); safe methods/HEAD/OPTIONS exempt. Bearer-token API
  routes do not need CSRF; never accept cookie auth without CSRF on mutating
  requests.
- Token scheme: session-bound synchronizer token generated with
  `crypto/rand`; sent as hidden form field and/or `X-CSRF-Token` header;
  configurable cookie/header/field names; rotate on login; canonical
  `csrf.invalid` error (mapped 403/419 by `web.ErrorMapping`).
- View helpers `csrfToken()` / `csrfField()` exposed to templates; generated
  gotmpl/Pug snippets include a meta tag and hidden form field; generated JS/TS
  HTMX/fetch helper reads the meta token and sets `X-CSRF-Token` (or uses a
  readable double-submit cookie if chosen; decision detail).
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
  `io.Reader` (Go-library style); Argon2id PHC strings via `hex/hash` first;
  bcrypt support only if an existing/approved dependency is used; comments/blank
  lines ignored; no plaintext passwords; file permissions documented. Tests use
  strings/`fstest.MapFS` and generated demos emit `users.htpasswd`; no separate
  memory provider. Implements `UserProvider` + `PasswordProvider`.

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
    `config/auth.toml`, login/logout/me handlers/routes, middleware wiring,
    sessions migration if DB, key generation command mount, and CSRF template
    snippets when web/auth is enabled.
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
- `key generate` CLI command in generated app/provider generates a 32-byte key
  (base64url), supports explicit `--write` to `.env`/secret file without
  silent overwrite; never accepts plaintext secrets in argv for encrypt/decrypt.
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

## 13. Non-goals / deferred

- No HRN/resource registry/resolver/HRN parser; no resource identity strings.
- No framework-owned user ORM/table, no auth UI views, no global `Auth::user`
  singleton/facade, no mandatory role/permission schema, no mandatory Casbin.
- Deferred slices: optional RBAC/Casbin (+SQL adapter/admin UI), JWT/API-key/
  OAuth/OIDC guards, password reset/email verification/remember-me/2FA, login
  throttling defaults, list filtering/field-level ABAC/multi-tenancy helpers,
  actor/queue principal propagation, `crypt` Lua module/CLI encrypt-decrypt/env
  encryption, introspection of auth resources.
- Trusted Lua policy (decision-6) unchanged; no sandboxing here.

## 14. Security checklist (must be tested)

- Sessions: HttpOnly/Secure/SameSite defaults, rotation on login, logout
  invalidation, fixation resistance, expiry/GC, cookie parse limits.
- CSRF: token unguessable/session-bound/rotated, reject missing/wrong token on
  mutating cookie-auth requests, exempt safe/bearer routes, no token in logs.
- Auth: generic invalid-credential errors/no enumeration, Argon2id password
  verification, constant-time token comparisons, rate-limit seam, no plaintext
  secrets/keys in logs/errors.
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
   `hex/crypt/provider` env/config keyring + `key generate` command.
2. **TASK-225 — session foundation** — `hex/session` core/manager + memory/file/
   SQL drivers + config/provider selection (DB if configured, file otherwise).
3. **TASK-226 — web security middleware** — session cookie middleware, CSRF
   middleware with token/header/form/view helpers, security headers; reuse
   `web` CORS.
4. **TASK-227 — auth core** — `hex/auth` Principal/context,
   `UserProvider[T]`/`PasswordProvider[T]`, abilities/policies/helpers,
   system/anonymous, canonical 401/403, no transport/model/session imports.
5. **TASK-228 — auth guards/providers** — session/basic/file guards and HTTP
   auth middleware + auth provider lifecycle/config (file provider handles
   string/bytes/FS test/demo sources).
6. **TASK-229 — authz integration** — model action ability mapping, route `Can`
   guard, default-deny/ownership conformance, named abilities.
7. **TASK-230 — auth generator + User model** — safe generated `User` model/
   migration/adapter, `init --auth` + `make auth`, login/logout/me/config/
   provider/sessions migration, basic/file guard selection flags, key command mount.
8. **TASK-231 — CSRF template/JS generator snippets** — gotmpl/Pug meta/hidden
   field + JS/HTMX/fetch header helper wired when auth/web CSRF is enabled.
9. **TASK-232 — docs + security audit** — auth/security guide/reference, threat
   model/checklist, end-to-end HTTP/session/CSRF/basic/file/crypt/authz tests,
   docs/example gates.

Deferred and intentionally not in m-20: optional RBAC/Casbin + SQL adapter,
JWT/API-key/OAuth adapters, password reset/2FA/remember/email verification,
crypt Lua/CLI encrypt-decrypt/env encryption, list filtering/ABAC/tenancy,
actor/queue propagation.

## 16. Open details for implementation

- Exact generator flags/commands (`init --auth`, `make auth`, `--guard`,
  `--rbac` later) and generated file set/login response shape (JSON vs HTML).
- Exact provider/guard interface names, `auth.Credentials` shape, and whether
  password reset adds separate optional interfaces.
- Session cookie/header/field defaults and CSRF synchronizer vs double-submit
  token choice; token rotation policy.
- Generated User model tags hiding `password_hash` and disabling default
  actions/projections; how much profile admin surface (if any) is generated.
- `auth/rbac` SQL adapter/schema choice when RBAC lands; Casbin model/config.
- Key command placement/name and `.env` writing safety/backup behavior.
