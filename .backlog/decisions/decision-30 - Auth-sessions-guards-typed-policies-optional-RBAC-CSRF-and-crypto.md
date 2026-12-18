---
id: decision-30
title: 'Auth: sessions, guards, typed policies, optional RBAC, CSRF and crypto'
date: '2026-12-18T21:37:00Z'
status: accepted
---
## Context

Decision-24 proposed an authz core built around principals, HRNs, a resource
registry, resolvers and Casbin. After reviewing Laravel/Rails/Phoenix patterns
and the error/model/repl/testing stacks now in place, the owner chose a simpler,
Laravel-style, security-first design: app-owned users, generated optional
user/password auth, two-layer identity (Principal vs application user), typed
Go abilities/policies without HRNs, secure session/CSRF/crypto defaults, and
optional RBAC/Casbin deferred to its own slice. The full contract is in
[ADR-0037](../../docs/adr/0037-auth-sessions-guards-and-typed-authorization.md)
and [doc-16](../docs/designs/auth/doc-16%20-%20Auth-sessions-guards-and-typed-authorization.md).

## Decision

- Split identity into `auth.Principal` (framework ID/roles/attributes in
  context) and typed application user loaded by the guard/provider
  (`auth.User[T](ctx)` / generated `CurrentUser(ctx)`). No `AuthRoles()`
  interface.
- Provider ports: `UserProvider[T]` (`FindByID`) plus `PasswordProvider[T]`
  (`Authenticate`, `SetPasswordHash`); generated SQL, htpasswd file, and Basic
  providers implement both; JWT/API-key/OAuth providers only need
  `UserProvider`.
- Authorization is typed Go split collection/resource abilities
  (`CollectionAbilities[T]` without resource, `ResourceAbilities[T]` with `*T`)
  plus named abilities, with `Check`/`Allows`/`Can`/`Require`/`Deny` helpers and
  convention mapping for model actions; resource-loading controllers/auth.Can
  load instances before ownership checks (404 before 403; dispatcher never
  fetches for ownership); default deny when authz is enabled; no HRN/resource
  registry/resolver layer.
- Default auth is session + password; app owns users/login/registration.
  `hex init --auth` and `hex make auth` scaffold app-owned `domain/user` as a
  safe `hex/model`, SQL migration/adapter, provider/auth config, login/logout/me
  handlers, an app `user create` CLI command, optional `--roles` simple claim,
  and wiring; no self-registration/change-password UI in m-20. Custom apps
  implement the provider ports against their own DB/API/IdP.
- Roles default to identity claims (`Principal.Roles`); no generated
  `user_roles` table and no Casbin dependency in core auth. `--roles` optionally
  adds a simple claim column on the generated User model; optional
  `hex/auth/rbac` over `hex/policy`/Casbin (plus SQL adapter and migration) is
  deferred to its own slice and is the single role/permission source when
  enabled; typed Go policies retain ownership/domain checks.
- New `hex/session` (file/SQL drivers; DB by default when configured, file for
  local/demo; tests use temp-dir file store or test-local Store, no shipped
  memory driver; Redis later) with secure cookie defaults/rotation; `hex/web/csrf` Laravel-hybrid CSRF middleware: canonical
  server-side session token rendered via meta/hidden `_csrf`, accepted as
  `X-CSRF-Token`, optional `__Host-XSRF-TOKEN` readable cookie for axios-style
  `X-XSRF-TOKEN` compatibility (never cookie-only trust), rotation/login-logout
  protection, generated gotmpl/Pug/JS/HTMX/fetch snippets; reuse `hex/web` CORS
  with explicit origins; security headers/middleware ordering fixed.
- Add `hex/crypt` AEAD keyring/rotation/context helpers and `HEX_APP_KEY`
  config/provider with an app-owned generated `myapp key generate` command;
  password salts stay internal to `hex/hash`; file provider supports Argon2id PHC
  + existing x/crypto bcrypt; JWT/OAuth keys separate/deferred; no hand-rolled
  crypto/raw keys in Lua. Default login attempts are throttled via
  `hex/ratelimit` (per-IP + identifier, canonical `rate_limited`/401 behavior).
- All auth/session/CSRF/crypto errors use canonical `hex/errors` and shared
  boundary reporting (401 unauthorized, 403 forbidden, csrf.invalid mapping,
  generic credential errors, safe payloads/no secrets/stacks, one report with
  correlation). Basic auth (`hex/auth/basic`) and htpasswd file provider
  (`hex/auth/file`, loading from `fs.FS`/path or bytes/string/reader so
  tests/demos need no separate memory provider) ship for demos/tests/local use.
- Implementation is infrastructure-first in m-20: crypt, session stores, web
  security middleware, auth core, guards/providers, authz integration, generated
  User/auth scaffold, CSRF frontend snippets, docs/security audit. Optional
  RBAC/Casbin, JWT/API-key/OAuth, password reset/2FA/remember, crypt Lua/CLI
  encrypt helpers, list filtering/ABAC/tenancy and actor/queue propagation are
  deferred.

## Consequences

- Decision-24's HRN/resource-registry direction is superseded; no HRN code,
  parser, registry or resolver is built.
- Apps get an opinionated Laravel-like default user/password/session setup with
  generated editable code, while existing user stores can implement the small
  provider interfaces.
- Authz remains type-safe and local; optional RBAC/Casbin adds dynamic role
  rules later without duplicating roles or changing policy code.
- Sessions/CSRF/CORS/crypto have one owner and security defaults; generated
  frontend templates carry required CSRF wiring.
- Auth errors, logging, telemetry and audit reuse the canonical error system.
- Deferred adapters remain additive behind the same guard/provider/policy
  seams; the security checklist in doc-16 is a required verification gate.
