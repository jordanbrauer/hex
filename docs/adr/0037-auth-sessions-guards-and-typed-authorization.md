# ADR 0037 — Auth, sessions, guards, and typed authorization

- **Status:** Accepted
- **Packages:** `hex/auth`, `hex/auth/provider`, `hex/auth/http`, `hex/auth/basic`, `hex/auth/file`, `hex/auth/rbac` (deferred), `hex/session`, `hex/session/{memory,file,sql,http}`, `hex/web/csrf`, `hex/crypt`, `hex/crypt/provider`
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
- **Typed authorization, no HRN.** Authorization is typed Go
  `Abilities[T]` keyed by action names, plus named abilities for standalone
  actions; `Principal`/resource pointers flow through `Check`/`Allows`/`Can`/
  `Require` helpers and `auth.Deny` returns canonical `forbidden` errors.
  Model action names map by convention (`index→viewAny`, `show→view`,
  `store→create`, `update→update`, `destroy→delete`); missing ability denies
  when authz is enabled. HRN/resource registry/resolvers are dropped.
- **Default auth + app-owned generated user.** Core hex owns guards, sessions,
  provider ports, middleware, policies, and errors; apps own their users and
  login flows. `hex init --auth` and `hex make auth` generate app-owned
  `domain/user` as a `hex/model` with auth-safe defaults (password hash hidden
  from public projections, default CRUD actions/projections disabled), raw SQL
  migration, SQL adapter, auth provider/config, login/logout/me handlers, and
  middleware wiring. Custom apps implement the provider interfaces against
  existing DB/API/IdP infrastructure.
- **Session defaults.** `hex/session` provides server-side sessions with
  DB-backed storage when a database is configured, file storage for local/demo
  apps, and memory for tests; Redis/later drivers use the same interface.
  Opaque random session IDs in secure `HttpOnly`/`SameSite` cookies; rotate on
  login, invalidate on logout.
- **CSRF/CORS/web security.** `hex/web/csrf` protects cookie-authenticated
  mutating requests with a session-bound token, canonical `csrf.invalid`
  errors, and view/JS helpers; bearer-token routes do not require CSRF.
  `hex/web` keeps opt-in explicit-origin CORS (never `*` with credentials) and
  owns security headers/middleware ordering. Generated gotmpl/Pug/HTMX/fetch
  snippets wire CSRF tokens when web auth is enabled.
- **Basic/file providers.** Ship HTTP Basic auth (TLS-only, no session/CSRF,
  401 + `WWW-Authenticate`) and an htpasswd-compatible file provider using
  `hex/hash` Argon2id (bcrypt only via an approved dependency). File loading
  accepts `fs.FS`/path or bytes/string/reader sources; tests/demos use strings or
  generated `users.htpasswd`, so no separate memory provider is needed.
- **Optional RBAC/Casbin is a separate later slice.** Default roles are
  app/IdP claims in `Principal.Roles`; core auth generates no `user_roles`
  table and has no Casbin dependency. When optional `hex/auth/rbac` lands,
  Casbin (`hex/policy`) owns dynamic role/permission rules through an adapter
  (including SQL), exposing `AssignRole`/`Grant`/`Revoke`/`Roles`/`Can`; typed
  Go policies retain ownership/domain checks and avoid duplicate role stores.
- **Crypto/key management.** Add `hex/crypt` (AEAD AES-256-GCM via stdlib,
  random nonce, versioned keyring, associated context, rotation) and
  `HEX_APP_KEY` config/provider plus a `key generate` command. Password salts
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
  session/CSRF middleware, auth core, guards/providers, authz integration,
  generated User/auth scaffold, CSRF template snippets, then docs/security
  audit. Optional RBAC/Casbin, JWT/API-key/OAuth, password reset/2FA/remember,
  crypt Lua/CLI encrypt helpers, and actor/queue propagation are deferred.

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
  with no HRN grammar/registry; optional RBAC/Casbin adds dynamic role rules
  later without duplicating roles.
- Sessions/CSRF/CORS/cookies/security middleware have explicit package owners
  and defaults; generated HTML/HTMX apps include the required CSRF wiring.
- Key management and encryption are centralized in a small AEAD keyring
  package rather than ad-hoc helpers; password salts remain internal to
  `hex/hash`.
- Auth errors project consistently through the error model to HTTP/Lua/MCP/
  REPL/CLI/logs/telemetry.
- Deferred authn adapters (JWT/API-key/OAuth), RBAC/Casbin, password reset/
  remember/2FA, and crypt Lua/CLI helpers remain additive behind the same
  provider/guard/policy seams.
