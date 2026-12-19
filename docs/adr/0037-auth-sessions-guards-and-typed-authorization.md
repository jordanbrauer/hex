# ADR 0037 — Auth, sessions, guards, and typed authorization

- **Status:** Accepted
- **Packages:** `hex/auth`, `hex/auth/provider`, `hex/auth/http`, `hex/auth/basic`, `hex/auth/file`, `hex/auth/rbac`, `hex/auth/rbac/provider`, `hex/policy/sql`, `hex/session`, `hex/session/{file,sql,http}`, `hex/web/csrf`, `hex/crypt`, `hex/crypt/provider`
- **Design:** [`doc-16`](../../.backlog/docs/designs/auth/doc-16%20-%20Auth-sessions-guards-and-typed-authorization.md)
- **Supersedes:** decision-24 (HRN/resource-registry proposal) for the auth/authz core direction
- **Relates to:** ADR-0011 (`hex/policy`/Casbin), ADR-0023 (frontend scaffolding), ADR-0036 (error model), decision-6 (trusted Lua), decision-11 (hex embeds nothing)

## Decision

Hex adopted a Laravel-style, opinionated auth/authz foundation with app-owned
users and strict package boundaries:

- **Two-layer identity.** `auth.Principal` (ID, kind, roles, attributes) is the
  framework identity carried in context for policies/logging/audit;
  `auth.User[T](ctx)` returns the application's typed user loaded by the
  guard/provider. No `AuthRoles()` interface; user providers map app
  records/claims into `(user *T, principal Principal)`.
- **Small provider ports.** `UserProvider[T]` supplies `FindByID`;
  `PasswordProvider[T]` adds `Authenticate` + `SetPasswordHash`. Generated SQL,
  htpasswd file (fs.FS/path/bytes/string) and Basic providers implement both; JWT/API-key/OAuth
  providers need only `UserProvider`.
- **Typed authorization, no HRN.** Authorization splits into typed
  `CollectionAbilities[T]` (`viewAny`/`create`, no resource) and
  `ResourceAbilities[T]` (`view`/`update`/`delete`/custom, loaded `*T`), plus
  named abilities for standalone actions; `Principal`/resource pointers flow
  through `Check`/`Allows`/`Can`/`Require` helpers and `auth.Deny` returns
  canonical `forbidden` errors. Model action names map by convention
  (`index→viewAny`, `show→view`, `store→create`, `update→update`,
  `destroy→delete`); missing ability denies when authz is enabled.
  Resource-loading controllers/`auth.Can` load instances before ownership
  checks (404 before 403); the dispatcher never fetches resources for ownership
  policy. HRN/resource registry/resolvers are dropped.
- **Default auth + app-owned generated user.** Core hex owns guards, sessions,
  provider ports, middleware, policies, and errors; apps own their users and
  login flows. `hex init --auth` and `hex make auth` generate app-owned
  `domain/user` as a `hex/model` with auth-safe defaults (password hash hidden
  from public projections, default CRUD actions/projections disabled), raw SQL
  migration, SQL adapter, auth provider/config, login/logout/me handlers, an app
  `user create` CLI command, and middleware wiring; no roles schema/`--roles`
  flag and no self-registration/change-password UI are generated. Custom apps
  implement the provider interfaces against existing DB/API/IdP infrastructure;
  simple roles are app-owned claims in `Principal.Roles` (code-as-policy).
- **Session defaults.** `hex/session` provides server-side sessions with
  DB-backed storage when a database is configured and file storage for
  local/demo apps; tests use the file store in `t.TempDir()` or a test-local
  Store (no shipped memory driver); Redis/later drivers use the same interface.
  Opaque random session IDs in secure `HttpOnly`/`SameSite` cookies; rotate on
  login, invalidate on logout.
- **CSRF/CORS/web security (Laravel hybrid).** `hex/web/csrf` protects
  cookie-authenticated mutating requests (including login/logout) with a
  server-side session token as the canonical source. Tokens are rendered via
  `csrfToken()`/`csrfField()` (meta + hidden `_csrf`) and accepted via
  `X-CSRF-Token`; an optional JS-readable `__Host-XSRF-TOKEN` cookie enables
  axios/Laravel-style `X-XSRF-TOKEN` compatibility, always verified against the
  session token (never cookie-only trust). Tokens rotate on login/logout;
  `csrf.invalid` errors map 403/419. Bearer-token routes do not require CSRF;
  same-origin defaults `SameSite=Lax`, cross-origin cookie SPAs need
  `SameSite=None; Secure` + explicit CORS credentials. `hex/web` keeps opt-in
  explicit-origin CORS (never `*` with credentials) and owns security
  headers/middleware ordering. Generated gotmpl/Pug/JS/HTMX/fetch snippets wire
  the tokens when web auth is enabled.
- **Basic/file providers.** Ship HTTP Basic auth (TLS-only, no session/CSRF,
  401 + `WWW-Authenticate`) and an htpasswd-compatible file provider supporting
  Argon2id PHC via `hex/hash` and bcrypt via the existing
  `golang.org/x/crypto/bcrypt` (no new module). Generated files use Argon2id;
  bcrypt entries are read/verified normally. File loading accepts `fs.FS`/path or
  bytes/string/reader sources; tests/demos use strings or generated
  `users.htpasswd`, so no separate memory provider is needed.
- **Default login throttle.** Login attempts use `hex/ratelimit` by default
  (per-IP + identifier, configurable limits) with canonical `rate_limited`/
  generic `unauthorized` behavior; auth core stays independent of ratelimit.
- **Optional managed RBAC is a separate opt-in slice.** Default auth generates
  no roles schema, no `user.roles` column, no `--roles` flag and no Casbin
  dependency; simple roles are app-owned claims mapped into `Principal.Roles`
  (Laravel-style code-as-policy). `hex init --auth --rbac` / `hex make auth --rbac` opts into managed RBAC: `hex/auth/rbac` over `hex/policy`/Casbin,
  neutral `authz_rules` SQL adapter/migration under `hex/policy/sql` (no
  Casbin-named table/columns), role enrichment and `AssignRole`/`Grant`/
  `Revoke`/`Roles`/`Permissions`/`Authorize` service + management CLI. Locked
  enforcement (Option A): typed `auth.Authorizer` abilities remain the single
  authorization spine and ownership/domain checks stay in Go; RBAC answers
  role/permission checks via helpers and never bypasses/replaces it. When
  RBAC is enabled it is the single role/permission source; no duplicate
  `user.roles` store. Core auth stays Casbin-free.
- **Crypto/key management.** Add `hex/crypt` (AEAD AES-256-GCM via stdlib,
  random nonce, versioned keyring, associated context, rotation) and
  `HEX_APP_KEY` config/provider plus an app-owned `myapp key generate` command
  mounted by generated apps. Password salts
  stay internal to `hex/hash`; JWT/OAuth signing keys are separate and
  deferred; no hand-rolled crypto or raw keys in Lua.
- **Canonical errors/reporting.** All auth/session/CSRF/crypto failures use
  `hex/errors` and the shared boundary reporting: 401 `unauthorized`, 403
  `forbidden`, `csrf.invalid` mapping, generic invalid-credential messages,
  safe public payloads, no secrets/policy internals/stacks, one structured
  log/telemetry report with correlation.
- **Boundary ordering:** recover → request ID/log → security headers → CORS →
  session → auth guard → CSRF → authz → handler.
- **Taskout is infrastructure-first** (m-20): crypt, session drivers, web
  session/CSRF middleware, auth core, guards/providers + default login throttle,
  authz integration, generated User/auth scaffold (login/logout/me + CLI user
  create; no self-registration/change-password UI), CSRF template snippets, then
  docs/security audit. Managed RBAC landed through m-21
  (`hex/auth/rbac`, `hex/auth/rbac/provider`, `hex/policy/sql`, `--rbac`
  scaffold). Deferred work is tracked explicitly in doc-16 §13: RBAC admin HTTP
  UI, Lua/REPL RBAC module, role hierarchy edge policy/ABAC expressions,
  tenant-scoped roles, list filtering/field-level policy, policy caching/
  distributed invalidation, CLI management polish, MCP/actor/queue principal
  propagation, automatic `security.denied` audit events; JWT/API-key/OAuth/
  JWKS, registration/change-password/password reset/email verification/
  remember/2FA/logout-all/distributed login throttle; browser auth acceptance
  tests, CORS/CSRF/authority edge hardening, trusted-proxy/TLS guidance,
  env-file encryption, crypt Lua/CLI encrypt-decrypt and re-encryption jobs;
  event-bus hardening, actor runtime/principal propagation, distributed
  session/cache drivers, and auth resource/OpenAPI error catalog introspection.

## Context

The prerequisite error system (ADR-0036) and model/action/Lua/testing stacks
are in place. Decision-24 proposed an HRN/resource-registry authorization core;
after reviewing Laravel/Rails/Phoenix patterns and prioritizing UX/security,
the owner chose typed Go policies and Laravel-style generated user/password
auth without HRNs, with optional RBAC/Casbin, secure session/CSRF/crypto
defaults, and explicit app-owned user providers so existing DB/API/IdP systems
can plug in.

## Consequences

- Apps can start with generated session/password auth (`hex init --auth` /
  `hex make auth`) or plug an existing user store via `UserProvider`/
  `PasswordProvider`; no framework user table/ORM.
- Authorization stays type-safe and local (`Abilities[T]` + `auth.Check/Can`)
  with no HRN grammar/registry; optional managed RBAC adds dynamic role rules
  through typed helpers without duplicating roles or policy storage.
- Sessions/CSRF/CORS/cookies/security middleware have explicit package owners
  and defaults; generated HTML/HTMX apps include the required CSRF wiring.
- Key management and encryption are centralized in a small AEAD keyring
  package rather than ad-hoc helpers; password salts remain internal to
  `hex/hash`.
- Auth errors project consistently through the error model to HTTP/Lua/MCP/
  REPL/CLI/logs/telemetry.
- Deferred authn adapters (JWT/API-key/OAuth), password reset/remember/2FA,
  RBAC admin UI/Lua/ABAC/caching, and crypt Lua/CLI helpers remain additive
  behind the same provider/guard/policy seams.
