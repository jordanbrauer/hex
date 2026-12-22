---
title: Threat model and security checklist
summary: "The hex auth and security threat model: protected assets, trust boundaries, attacker capabilities, implemented controls, verification checklist, accepted residual risks, and deferred features."
aliases: [threat model, security model, security checklist, auth threat model, csrf threat model, session threat model, security boundaries]
tags: [operations, security]
owner: "@jordanbrauer"
verified_until: 2027-06-18
---

# Threat model and security checklist

hex ships an opinionated security foundation: session and Basic authentication,
htpasswd file users, typed authorization, Laravel-hybrid CSRF, secure cookie
defaults, CORS/security headers, AEAD encryption with key rotation, and
canonical error reporting. It does **not** own your users, registration or
password-reset policy, authorization model, or infrastructure TLS. This page
states what the framework protects, where the trust boundaries are, which
controls are implemented and tested, and which risks remain yours or are
deferred.

The package contracts live in [[Auth]], [[Policy]], [[RBAC management]],
[[Session]], [[CSRF]], [[Crypt]], and [[HTTP server]]; task-oriented
walkthroughs are in [[Authorize requests with auth]], [[Manage roles with RBAC]],
[[Store server-side sessions]], and [[Encrypt data and manage app keys]]. The
deployment path is in [[Deploy, observe and secure a hex app]].

## Scope and protected assets

| Asset | Why it matters | Primary controls |
|---|---|---|
| User passwords | Reuse across sites; offline cracking if a hash leaks | Argon2id hashing via [[Hashing|hex/hash]]; bcrypt verification compatibility; generic credential errors; passwords never logged or returned |
| Password hashes and role claims | Offline cracking or claim harvesting | Hidden from every public model projection and serializer; user model CRUD disabled by default |
| Session identifiers and cookies | Bearer credentials for browser sessions | 256-bit random IDs, hash-at-rest stores, `Secure`/`HttpOnly`/`SameSite` defaults, rotation on login, destruction on logout, cookie limits |
| CSRF tokens | Prevent cross-site state changes with ambient cookies | Session-bound canonical token, constant-time comparison, rotation on login, clear on logout, hybrid form/header/XSRF support |
| Authorization decisions | Prevent privilege escalation and cross-tenant access | Typed Go policies, default deny, split collection/resource abilities, load-before-check ordering, safe denial metadata |
| Role/permission policy rows (`authz_rules`) | Prevents unauthorized role grants, denial bypass, or policy leakage | Typed Option A abilities, single role source when managed RBAC is enabled, explicit allow/deny with deny precedence, neutral `authz_rules` migration, local-only management CLI, generic denial errors without roles/policy rows |
| Application encryption keys and ciphertext | Protect secrets at rest | AES-256-GCM with random nonces, versioned keyring, associated-data context, redacted diagnostics, app-owned key command |
| User and domain data | Confidentiality and integrity | Application-owned repositories and migrations; parameterized SQL in generated adapters; authenticated encryption for sensitive columns |

## Trust boundaries and assumptions

```text
browser / API client
  │  TLS (terminated by the proxy or the server)
  │  cookies, CSRF headers/fields, CORS, Basic Authorization
  ▼
hex HTTP server (web → security headers → CORS → session → auth → CSRF → authz)
  │
  ├─ application providers, controllers, model dispatcher/projections
  ├─ session store (SQL when a database is configured, file otherwise)
  ├─ user/provider store (app SQL repository, htpasswd file, custom provider)
  ├─ policy store (optional managed RBAC: app-owned neutral authz_rules table)
  ├─ secret source (environment/secret manager → crypt keyring)
  └─ trusted local tooling (CLI user/key/rbac commands, migrations, Lua plugins, REPL)
```

- **TLS is assumed for anything reachable off-host.** The framework sets HSTS
  only when the request is HTTPS or a trusted proxy reports HTTPS; configure
  `SecurityHeaders.TrustProxy` only when a trusted proxy overwrites
  `X-Forwarded-Proto`. Session cookies default to `Secure`; disable that only
  for local plain-HTTP development.
- **Proxies are trusted only when configured.** Client IP extraction for login
  throttling defaults to `Request.RemoteAddr` and ignores forwarding headers.
  Supply a trusted `SessionOptions.IPFunc` (or provider `IPFunc`) when behind
  a proxy, and never trust client-supplied forwarding headers directly.
- **Apps own their identity source and authorization model.** User schemas,
  migrations, repositories, role claims, and which routes or projections are
  mounted belong to the application.
- **Lua plugins, template scripts, REPL hooks, and the REPL are trusted
  repo-local code.** They run with the repository's authority and have no
  sandbox; the plugin threat model is in `SECURITY.md` and
  [[Lua plugins]].
- **Generated code is ordinary editable source.** Review it like application
  code after generation; the scaffolder wires defaults, it does not hide the
  implementation.

## Threat analysis and implemented controls

### Session hijacking, fixation, and replay

- **Controls:** `hex/session` creates 32-byte `crypto/rand` IDs encoded as 43
  base64url characters and validates them before any store access. Shipped
  stores persist only a SHA-256 hash of the ID (file name or `id_hash` column).
  Cookies default to `hex_session`, `Path=/`, `Secure`, `HttpOnly`,
  `SameSite=Lax`; `SameSite=None` requires `Secure`. Login rotates the session
  ID and destroys the old record; logout destroys the session and expires the
  cookie. Absolute lifetime (default 2h) and idle timeout (default 30m) are
  enforced; expired/corrupt records fail closed and are removed. Requests are
  bounded (8192-byte Cookie header, 256-byte session cookie value, 64 cookies
  by default) and duplicate session cookies or malformed IDs are rejected or
  cleared.
- **Drivers:** SQL over `hex/db` when a database is configured, local file store
  otherwise. There is no shipped memory session driver; tests use a temp-dir
  file store or test-local `Store`. File stores enforce `0700` directories,
  `0600` files, regular non-symlink files, and no-follow opens on Unix.
- **Residual limits:** the file store is single-host; use SQL for replicas.
  Concurrent saves of the same session follow last-write-wins semantics.

### Cross-site request forgery

- **Controls:** `hex/web/csrf` protects unsafe methods on cookie-authenticated
  requests, including `POST /login` and `POST /logout`. The canonical 32-byte
  token lives in the server-side session and is rendered by `csrfToken()` /
  `csrfField()` (meta tag and hidden `_csrf`) and accepted via `X-CSRF-Token`,
  the `_csrf` form field, or `X-XSRF-TOKEN`. The optional JS-readable
  `__Host-XSRF-TOKEN` cookie mirrors the canonical token; it is never trusted
  on its own, and every candidate is compared in constant time to the session
  token. Tokens rotate with the session on login and clear with the session on
  logout. Failures return canonical `csrf.invalid` (403 by default, or 419 via
  `csrf.ErrorMapping`) without echoing any token. Safe methods are exempt;
  bearer requests are exempt only when no active session is present, so cookie
  auth can never bypass CSRF.
- **Residual limits:** `Options.Exempt` and custom `Options.IsBearer`
  classifiers are application escape hatches; a mistake there disables CSRF for
  matching routes. Bearer-token routes must still authenticate and reject
  invalid bearer credentials. The XSRF cookie is always `Secure` because of the
  `__Host-` prefix; on plain-HTTP local development use the meta token rather
  than relying on that cookie.

### Credential theft, enumeration, and brute force

- **Controls:** password providers return the same generic canonical
  `unauthorized` error for unknown accounts and wrong passwords; SQL and file
  providers still run dummy Argon2id verification so timing does not trivially
  reveal account existence. `hex/auth/http.Attempt` applies a default failure
  throttle backed by `hex/ratelimit`: 5 failures per 15 minutes per hashed
  client IP + lowercased identifier, bounded to 4096 keys; successful logins do
  not consume failure budget. Exhausted budgets return canonical `rate_limited`
  (429) before credential verification. `auth.Credentials` redacts passwords
  in every formatting/JSON path. Generated `user create` reads passwords from
  stdin or a hidden terminal prompt, hashes with `hex/hash`, and never accepts
  a password argument or prints the hash.
- **Basic and htpasswd:** HTTP Basic is stateless (no session, no cookie, no
  CSRF) and requires TLS by default, returning a generic 401 with
  `WWW-Authenticate` on plain HTTP or bad credentials. htpasswd files accept
  Argon2id PHC and bcrypt hashes, reject malformed/duplicate entries and
  unsafe permissions or symlinks, and rewrite writable path files atomically
  with mode `0600`. There is no separate memory provider; tests/demos use
  string/bytes/reader/FS sources or generated `users.htpasswd`.
- **Residual limits:** Basic credentials repeat on every request, so TLS and
  proxy hygiene are mandatory; the login throttle is per-process in memory
  (not shared across replicas) and does not replace a gateway/WAF limit. Login
  request body size limits and account lockout policy are application or
  deployment concerns.

### Authorization bypass, enumeration, and policy leakage

- **Controls:** `hex/auth` is typed Go policy with no HRN/resource registry and
  no global mutable authorizer. Missing abilities, missing resource types, and
  a missing authorizer fail closed; anonymous/unauthorized callers get 401,
  authenticated denials get 403 with only safe `action`, `resource_type`, and
  `resource_id` attributes. Arbitrary policy errors are canonicalized so role
  lists, callback reasons, and custom attributes cannot leak. Resource routes
  load the `*T` before checking ownership so a missing record is 404 before
  401/403 (`authhttp.Can` also stores the loaded resource for the handler).
- **Model boundary:** `hex/model/authz` evaluates collection and named
  abilities in the dispatcher and deliberately defers defined resource
  abilities to resource-loading controllers or `authhttp.Can` route guards.
  The dispatcher never fetches resources or invokes resource callbacks.
- **Residual limit:** because the dispatcher does not load resources, exposing a
  resource-action model over a projection without a resource-loading guard
  (for example Lua, MCP, or CLI model commands) leaves ownership checks
  deferred. Restrict `Options.Actions`/`WithoutCRUD` on those projections or
  enforce `auth.Check` in custom handlers. The generated `User` model disables
  default CRUD actions for this reason.
- **Managed RBAC (optional):** default auth remains role-free — no
  `user.roles` column, no `user_roles` table, no `--roles` flag; custom
  providers/IdPs map simple claims into `Principal.Roles` (code-as-policy).
  `hex init --auth --rbac` / `hex make auth --rbac` opts into `hex/auth/rbac`
  over `hex/policy`/Casbin with the neutral `authz_rules` SQL adapter under
  `hex/policy/sql`. There is no `casbin_rule`/`ptype`/`v0..v5` schema, and no
  duplicate policy store, engine, wrapper, or provider; `hex/auth` core has no
  Casbin dependency. Option A keeps typed `auth.Authorizer` abilities as the
  single enforcement spine: RBAC only answers permission questions via
  `Allow`/`Collection`/`Named`/`Resource`/`Authorize`/`Require`, ownership and
  domain checks stay typed Go, and missing abilities/Authorizer/Service fail
  closed. Role assignments use transitive Casbin hierarchy with cycle/self
  rejection; grants require explicit `allow`/`deny` effects, allow only the
  exact `*` wildcard for resource/action, and deny takes precedence. When
  enabled, RBAC is the single authoritative role source: `Enricher` replaces
  `Principal.Roles` with effective roles for custom, session, basic, and file
  guards, and `Reload` refreshes `authz_rules` in place while preserving guard
  wiring. `authz_rules` errors (`policy.sql.invalid_rule`/`exists`/`corrupt`/
  `store_failed`) and RBAC errors (`auth.rbac.invalid_request`/`policy_failed`/
  `invalid_config`/`not_initialized`/`disabled`) use canonical messages and safe
  metadata; RBAC denials carry only `action`/`resource`, never roles, subjects,
  effects, or policy rows.
- **RBAC residual limits:** the generated `rbac` CLI is trusted local tooling
  with full authority to mutate policy and is not authenticated by itself;
  policy mutations are not audit-logged automatically. `authz_rules` is
  app-owned data (review/back up manual changes), applications must run the
  migration before Boot, and Boot fails closed if the table or database is
  missing. Disabling RBAC restores provider/IdP claims; running two role
  sources at once is an application error. External SQL changes require
  `Reload`/`LoadPolicy` and are not pushed cross-process. Role hierarchy edge
  policy/ABAC, tenant-scoped roles, list/field-level filtering, and policy
  caching/distributed invalidation remain deferred.

### Secret and key compromise

- **Controls:** `hex/crypt` uses AES-256-GCM from the standard library with a
  fresh random nonce per encryption, a versioned envelope, and associated-data
  context. Context mismatch and tampering fail closed. The keyring supports
  current plus previous keys for rotation without re-encrypting everything at
  once. `Key`, `Keyring`, and the crypt provider redact key material and source
  configuration under all `fmt` verbs and JSON diagnostics; logs contain only
  key IDs and counts. `myapp key generate` prints a key once to stdout or
  writes `HEX_APP_KEY=<key>` atomically with mode `0600`, refuses silent
  overwrite without `--force`, and rejects positional arguments without echoing
  them. Key resolution precedence is explicit `KeySource`, environment, then
  config.
- **Generated auth defaults:** the generated `User` model hides `password_hash`
  from HTTP, Lua, CLI, JSON, YAML, and TOML;
  default model CRUD/projections are disabled; login responses expose only
  `id` and `email`. The generated app mounts `/login`, `/logout`, and `/me`
  only — no self-registration, change-password, or reset UI.
- **Residual limits:** keys in TOML files or shell history are easy to leak;
  prefer environment variables or a secret manager. `HEX_APP_KEY_PREVIOUS`
  keeps old keys valid until retired. Password salts stay internal to
  `hex/hash`; JWT/OAuth signing keys are separate and deferred.

### CORS, headers, and transport misconfiguration

- **Controls:** baseline security headers default to
  `X-Content-Type-Options: nosniff`,
  `Referrer-Policy: strict-origin-when-cross-origin`,
  `X-Frame-Options: DENY`, and HSTS on HTTPS/trusted-proxy HTTPS with a
  one-year max age; CSP is configurable and empty by default. CORS is opt-in
  and explicit-origin; `ValidateCORSConfig` rejects `*` combined with
  credentials, `*` mixed with explicit origins, and malformed origins, and
  `hex/web/provider` fails registration on unsafe config. Preflight requests
  short-circuit before session/auth/CSRF and still carry security headers.
  Recommended order is recover → request ID/log → security headers → CORS →
  session → auth guard → CSRF → authz → handler.
- **Residual limits:** enabling `Options.CORS: true` sends wildcard origins
  without credentials; do not use it for cookie-authenticated cross-origin
  apps. A custom `UnsafeAllowOriginFunc` bypasses origin-list validation and
  must not return `*` with credentials. CSP is the application's policy.
  `TrustProxy` must only be set behind a proxy that overwrites forwarding
  headers. Middleware that adds security headers after a response commits is
  ineffective; set headers before writing.

### Logging, errors, and observability

- **Controls:** auth/session/CSRF/crypto failures use canonical `hex/errors`
  codes and kinds (`unauthorized`, `forbidden`, `not_found`, `rate_limited`,
  `csrf.invalid`, `session.*`, `auth.*`, `crypt.*`). The shared HTTP boundary
  renders RFC 9457 `application/problem+json` containing only the wire-safe
  envelope, public attrs/details, and request/trace correlation. Causes and
  stack traces stay in local logs only. Session/auth guards attach the
  authenticated Principal ID to log correlation, so one boundary report carries
  request/trace/principal fields without exposing the principal in public
  payloads or metric labels. Tokens, passwords, hashes, and keys are never
  logged or included in errors.
- **Residual limits:** the optional `security.denied` audit notification/event
  is not emitted automatically by core auth; applications may emit their own
  audit events from an error reporter or middleware. Actor/queue principal
  propagation is deferred. Structured error reporting remains synchronous.

## Security checklist

Use this before shipping an auth-enabled app:

- [ ] TLS is terminated at the app or a trusted proxy that overwrites
  `X-Forwarded-Proto`; `TrustProxy` is enabled only for that proxy.
- [ ] Session cookies keep `Secure`, `HttpOnly`, `SameSite=Lax` defaults (use
  `SameSite=None; Secure` only for cross-origin cookie SPAs with explicit CORS
  credentials). Consider a `__Host-` cookie name for stronger scoping.
- [ ] `hex/session/http` runs before auth and CSRF; session rotation happens on
  login and destruction on logout; old IDs stop loading immediately.
- [ ] Mutating cookie routes, including login/logout, run behind
  `hex/web/csrf`; `csrf.invalid` maps to 403 or 419; no token appears in logs,
  URLs, or responses; `Exempt`/`IsBearer` are narrow and reviewed.
- [ ] Passwords use `hex/hash` Argon2id (or bcrypt only for existing htpasswd
  compatibility); invalid credentials return generic 401; the default login
  throttle is enabled; custom `IPFunc` is behind a trusted proxy.
- [ ] HTTP Basic requires TLS unless explicitly allowed for local development;
  htpasswd files are mode `0600`/`0400`, non-symlink, and ignored by git.
- [ ] The generated `User` model still hides `password_hash`; default CRUD
  and MCP/Lua/CLI model actions stay disabled unless deliberately exposed.
- [ ] Authorization uses typed `Authorizer` abilities; public actions are
  explicit with `Allow()`; resources load before ownership checks (404 before
  403); model projections that cannot load resources restrict their actions.
- [ ] Denial payloads carry only safe metadata; policy internals, roles, and
  record fields beyond an ID never appear in public errors.
- [ ] If managed RBAC is enabled: `authz_rules` is migrated/reviewed; RBAC is
  the single role source (no `user.roles`/`user_roles`/`--roles` or dual
  custom claims); denied defaults are intentional; deny rules win over allow;
  the management CLI stays local; and no roles, subjects, or policy rows appear
  in HTTP/Lua/MCP/CLI/model errors or logs.
- [ ] `HEX_APP_KEY` (and any `HEX_APP_KEY_PREVIOUS`) comes from the environment
  or a secret manager; keys are rotated with version IDs; generated key files
  are `0600`; no key material appears in logs or diagnostics.
- [ ] CORS is explicit-origin; wildcard origins never carry credentials; CSP and
  other security headers match the app; security headers are set before the
  response commits.
- [ ] Logs/telemetry receive one canonical boundary report with request/trace/
  principal correlation; public payloads never carry causes, stacks, secrets,
  tokens, or password hashes.
- [ ] Lua plugins/REPL/admin surfaces are not reachable over untrusted networks;
  they are trusted repo-local code with no sandbox.

## Deferred features and accepted limits

These are intentionally not part of the current auth/security foundation or
the managed RBAC slice (doc-16 §13):

- **RBAC/managed authorization:** admin HTTP UI, Lua/REPL RBAC management
  module, role hierarchy edge policy and ABAC expressions, tenant-scoped roles,
  list/query filtering and field-level policy, policy caching/distributed
  invalidation, CLI management polish, MCP/actor/queue principal propagation,
  and automatic `security.denied` audit events. Default non-RBAC roles remain
  provider/IdP claims.
- **Authentication/flows:** JWT guard/JWKS, API-key guard, OAuth/OIDC adapters,
  self-registration/change-password UI, password reset/email verification,
  remember-me, 2FA, logout-all/session revocation, distributed login throttle,
  and OAuth/identity-provider integration.
- **Security/browser/runtime:** browser auth acceptance smoke tests, CORS/CSRF/
  authority edge-case hardening, trusted-proxy/TLS production guidance, env-file
  encryption, `crypt` Lua module or CLI encrypt/decrypt helpers, and key
  rotation/re-encryption jobs.
- **Platform/integration:** event-bus hardening, actor runtime/principal
  propagation, distributed session/cache drivers, and introspection of auth
  resources/OpenAPI error catalog.
- Trusted Lua policy (decision-6) is unchanged; there is no sandbox, and no
  memory session/auth provider driver is shipped (tests use file/string/FS/
  test-local implementations).

Automatic `security.denied` audit events and policy-mutation audit logging may
be emitted explicitly by applications from an error reporter or middleware. If
your threat model requires any deferred item, build it on the same seams
(`UserProvider`/`PasswordProvider`, `Guard`, `Authorizer`, `hex/policy`,
`session.Store`, `web.ErrorMapping`) rather than adding a second auth/policy
stack.
