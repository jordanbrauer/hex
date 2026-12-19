---
title: RBAC management
summary: "Reference for the optional managed RBAC stack: hex/auth/rbac service and Option A helpers, neutral authz_rules schema and policy/sql adapter, hex/auth/rbac/provider config/lifecycle, generated --rbac scaffold and app rbac CLI, enrichment, errors, and deferred work."
aliases: [rbac management reference, rbac reference, managed rbac reference, hex/policy/sql, authz_rules, policy sql adapter]
tags: [reference, security, auth]
verified_until: 2027-06-18
infobox:
  package: "`hex/auth/rbac`"
  subpackages: "`hex/auth/rbac/provider`"
  config: "`auth.rbac.*`, `HEX_RBAC_*` ([[Configuration]])"
  related: "[[Auth]], [[Policy]], [[Model authorization]], [[Manage roles with RBAC]], [[Threat model and security checklist]]"
---

# RBAC management

Managed RBAC is the optional authorization slice built when an app outgrows
static role claims but still wants typed Go authorization. It is composed of:

| Package / surface | Owns | Depends on |
|---|---|---|
| `hex/auth/rbac` | `Service` (role/permission CRUD, `Allows`/`Authorize`), `Enricher`, context helpers (`WithService`/`ServiceFrom`), typed ability helpers (`Allow`/`Collection`/`Named`/`Resource`/`Authorize`/`Require`) over `hex/policy` | `hex/auth`, `hex/errors`, `hex/policy` (+ stdlib only) |
| `hex/auth/rbac/provider` | Embedded `rbac.toml`/`rbac.cue`, config/env resolution, lazy bindings, Boot/Reload/Shutdown, neutral `hex/policy/sql` enforcer over `hex/db` | `hex/auth/rbac`, `hex/config`, `hex/container`, `hex/errors`, `hex/log`, `hex/policy`, `hex/policy/sql`, `hex/provider` |
| `hex/policy/sql` | Neutral `authz_rules` table migrations and `policy.Adapter` implementation over `*sql.DB` | `hex/errors`, `hex/policy` (+ stdlib) |
| `hex/policy` | Casbin wrapper, memory/file/FS adapters, read-only Lua `policy` module | Casbin |
| `hex/auth` core | Principals, typed `Authorizer`, guards/adapters boundary | stdlib + `hex/errors` only; no Casbin |
| Generated scaffold | `authz_rules` migration, `app/provider/rbac.go`, `[rbac]` config, Option A Authorizer, `app/command/rbac` | generated app code + the packages above |

There is no duplicate policy store, engine, wrapper, DSL, or provider. Casbin
stays behind `hex/policy`; `hex/policy/sql` is the only SQL policy adapter;
`hex/auth/rbac/provider` is the only managed RBAC provider. Default auth and
non-RBAC apps stay role-free with no `user.roles` column, no `user_roles`
table, no `--roles` flag, and no Casbin dependency.

## Neutral schema (`authz_rules`)

`hex/policy/sql` stores rules in `authz_rules`:

| Column | Value |
|---|---|
| `kind` | `grant` (Casbin `p`) or `role` (Casbin `g`) — enforced by CHECK constraint |
| `subject` | User/principal ID or role name |
| `object` | Assigned role for `role` rows; resource for `grant` rows |
| `action` | Resource action for `grant`; empty for `role` |
| `effect` | `allow` or `deny` for `grant`; empty for `role` |

A unique constraint covers `(kind, subject, object, action, effect)`. The
schema never uses `casbin_rule`, `ptype`, or `v0..v5`. Embedded SQLite and
Postgres up/down migrations live under `policy/sql/migrations/` and are
exposed via `policysql.MigrationSQL(dialect)`; `policysql.Migrate(ctx, db,
dialect)` runs the idempotent up statement for tests/tooling. `Store.List(ctx,
Filter)` returns neutral `Record`s with wildcard filters; malformed stored rows
return `ErrCorrupt`.

`hex/policy/sql` errors: `ErrInvalidConfig` (`policy.sql.invalid_config`),
`ErrInvalidRule` (`policy.sql.invalid_rule`), `ErrUnsupportedPolicy`
(`policy.sql.unsupported_policy`), `ErrCorrupt` (`policy.sql.corrupt`),
`ErrExists` (`policy.sql.exists`), `ErrStore` (`policy.sql.store_failed`).
`LoadPolicy` re-reads the table, `SavePolicy` replaces it transactionally, and
`AddPolicy`/`RemovePolicy`/`RemoveFilteredPolicy` map `p`/`g` rows to neutral
rows with dialect-correct placeholders.

## Service API (`hex/auth/rbac`)

| Symbol | Signature / key behaviour |
|---|---|
| `NewEnforcer` | `func NewEnforcer(adapter policy.Adapter) (*policy.Enforcer, error)` — default four-token `p` + two-token `g` model (role hierarchy, `*` resource/action wildcards, allow/deny with deny precedence). |
| `New` | `func New(enforcer *policy.Enforcer) (*Service, error)` — wraps an existing compatible enforcer; validates the model shape. |
| `AssignRole` | `func (s *Service) AssignRole(ctx, subject, role string) error` — idempotent `g` assignment; supports role hierarchy; rejects self-assignment and cycles. |
| `RemoveRole` | `func (s *Service) RemoveRole(ctx, subject, role string) error` — removes the direct assignment; idempotent. |
| `Grant` | `func (s *Service) Grant(ctx, subject, resource, action string, effect Effect) error` — adds an explicit `allow`/`deny` `p` rule; resource/action may be `*`. |
| `Revoke` | `func (s *Service) Revoke(ctx, subject, resource, action string, effects ...Effect) error` — removes one effect or every effect for the triple; idempotent. |
| `Roles` | `func (s *Service) Roles(ctx, subject string) ([]string, error)` — effective direct + inherited roles, sorted. |
| `Permissions` | `func (s *Service) Permissions(ctx, subject string) ([]Permission, error)` — effective direct + inherited `{Resource, Action, Effect}` entries, sorted. |
| `Allows` | `func (s *Service) Allows(ctx, principal auth.Principal, resource, action string) (bool, error)` — unauthenticated principals yield false without error. |
| `Authorize` | `func (s *Service) Authorize(ctx, principal auth.Principal, resource, action string) error` — nil, canonical `unauthorized` (401), or canonical `forbidden` (403) with only `action` and `resource` attrs. |
| `Enrich` | `func (s *Service) Enrich(ctx, principal auth.Principal) (auth.Principal, error)` — replaces roles on a clone; anonymous gets no roles. |
| `NewEnricher` / `Enricher.Enrich` | `func NewEnricher(service *Service) (*Enricher, error)` / `Enrich(ctx, principal) (auth.Principal, error)` — single role source helper. |
| `Enricher.Context` | `func (e *Enricher) Context(ctx context.Context) context.Context` — installs the RBAC Service for ability helpers. |
| `WithService` / `ServiceFrom` | Context install/read for the RBAC Service. |
| `Allow` / `Collection` / `Named` | `func(resource, action string) auth.PolicyFunc` — Option A typed ability callbacks. |
| `Resource` | `func Resource[T any](resource, action string) auth.ResourceFunc[T]` — ignores the resource value; ownership stays in Go. |
| `Authorize` / `Require` helper | `func(ctx, principal, resource, action) error` — imperative Option A helper; fails closed with canonical forbidden when no Service is in context. |

Constants and types: `Effect` (`EffectAllow = "allow"`, `EffectDeny =
"deny"`), `Permission{Resource, Action, Effect}`, `AttrResource = "resource"`.
Default `model.conf` matcher: `g(r.sub, p.sub) && (r.obj == p.obj || p.obj ==
"*") && (r.act == p.act || p.act == "*")` with effect `some(allow) &&
!some(deny)`.

### Naming, wildcards, effects, hierarchy

- Subject/role/resource/action: non-empty, no leading/trailing whitespace, no
  comma, whitespace, or control characters.
- Wildcard is accepted only as the exact token `*`, and only for grant
  resource/action. Wildcard subjects/roles and partial wildcards return
  `ErrInvalid` (`auth.rbac.invalid_request`, `invalid_argument`).
- `Grant` requires a valid effect; `Revoke` accepts zero or one effect. Deny
  takes precedence over allow for the same subject/resource/action.
- Role hierarchy is transitive through `AssignRole`; `Roles`/`Permissions`
  include inherited entries, and cycles/self-assignment are rejected.
- `Allows` checks `principal.ID`; `Enrich` replaces `Principal.Roles` on a
  clone with RBAC effective roles (preserving ID, kind, and attributes).

### Option A enforcement

Typed `auth.Authorizer` abilities are the single enforcement spine. RBAC
helpers answer permission questions inside abilities; missing abilities, a
missing Authorizer, or a missing Service fail closed. Ownership and domain
checks remain typed Go. Load resources before authorization (404 before
401/403) with `authhttp.Can`/controllers; the model dispatcher defers resource
abilities as described in [[Model authorization]]. Denial errors carry only
`action` and `resource` (RBAC) or `action`/`resource_type`/`resource_id`
(`auth.Deny`) — never roles, subjects, effects, or policy rows.

## Provider (`hex/auth/rbac/provider`)

Config keys use the provider namespace: the default standalone namespace is
`rbac` (`rbac.enabled`/`rbac.dialect` from `rbac.toml`); the generated app
registers `provider.RBAC()` with namespace `auth.rbac`, so `config/auth.toml`
`[rbac]` resolves as `auth.rbac.enabled`/`auth.rbac.dialect`.

| Config key(s) / env | Default | Meaning |
|---|---|---|
| `rbac.enabled` (or `auth.rbac.enabled`) / `HEX_RBAC_ENABLED` | `true` | Toggle managed RBAC. Disabled skips database/enforcer resolution and leaves custom `Principal.Roles` claims untouched; component bindings return `auth.rbac.disabled`. |
| `rbac.dialect` (or `auth.rbac.dialect`) / `HEX_RBAC_DIALECT` | `""` | `sqlite`/`postgres` (aliases accepted); empty derives from `database.driver`, SQLite fallback. Invalid values fail Boot with `auth.rbac.invalid_config`. |

Provider fields: `Binding` (`"rbac"`), `Namespace` (`"rbac"`), `DBBinding`
(`"db"`), `DBNamespace` (`"database"`). Bindings after Boot:
`rbac` (`*Services` with `Config`, `Enforcer`, `Service`, `Enricher`),
`rbac.config`, `rbac.service`, `rbac.enricher`, `rbac.enforcer`.

Lifecycle: Register only installs lazy singletons (no I/O, no
`container.Make`, no goroutine); Boot resolves config/database, builds the
`policy/sql` adapter and RBAC enforcer/service/enricher, loads `authz_rules`,
and activates bindings; Reload reloads rules in place on the existing enforcer
when database/dialect are unchanged (preserving Service/Enricher identity and
auth guard wiring), otherwise rebuilds transactionally and keeps previous
services on failure; Shutdown clears state/bindings without closing the
database. Resolving before Boot or after Shutdown returns
`auth.rbac.not_initialized`. The provider never owns the database or runs
migrations.

`hex/auth/provider` resolves the default `rbac.enricher` binding, wraps custom,
session, basic, and file providers so `FindByID`/`Authenticate` results have
`Principal.Roles` replaced with RBAC roles, and installs the RBAC Service in
request context after authentication. Register RBAC before auth so Boot order
is correct. `Reload` preserves auth guard wiring for unchanged DB/dialect; if
the enricher object itself is replaced, reload auth as well.

## Generated scaffold and app CLI

`hex init --auth --rbac` / `hex make auth --rbac` (requires `--auth` and a
database) adds:

- `database/migrations/<ts>_create_authz_rules.{up,down}.sql` (neutral schema
  above, never `casbin_rule`/`ptype`/`v0..v5`/`user_roles`);
- `app/provider/rbac.go` — `provider.RBAC()` with `Namespace: "auth.rbac"`,
  wired after the database and before `provider.Auth()`;
- `config/auth.toml` `[rbac] enabled = true`, `dialect = ""`;
- `rbacprovider.Configs()` in `app/provider/config.go`;
- Option A RBAC helpers in the generated `Authorizer` (ownership stays Go);
- `app/command/rbac/root.go` mounted in the app command tree.

App CLI commands:

| Command | Notes |
|---|---|
| `myapp rbac assign <subject> <role>` | Assign a role; supports role hierarchy. |
| `myapp rbac remove <subject> <role>` | Remove direct assignment (idempotent). |
| `myapp rbac grant <subject> <resource> <action> [--effect allow\|deny]` | Default allow; invalid effect returns `rbac.invalid_effect`. |
| `myapp rbac revoke <subject> <resource> <action> [--effect allow\|deny]` | Omit `--effect` to revoke all effects. |
| `myapp rbac list <subject>` | Prints `roles: ...` and sorted permissions (`(none)` when empty). |

CLI output is plain text (safe/clear subject/role/resource/action/effect values
only) and persists through `authz_rules`. Treat it as trusted local operator
tooling; do not expose it over HTTP.

## Guards, custom providers, upgrade notes

Session, basic, and file guards all receive RBAC-enriched principals when the
provider is enabled; without RBAC, custom providers map app/IdP role claims into
`Principal.Roles` and typed policies use `auth.AnyRole`/`AllRoles`. With RBAC
enabled it is the single role source: `Enrich` drops stale custom claims, so
migrate by importing existing roles into `authz_rules` (CLI or one-time SQL),
switching typed abilities to RBAC helpers, and removing the old role column or
claim mapping rather than editing two sources. To roll back, disable the
provider and restore the claim mapping; keep the table until intentionally
dropped. Detailed upgrade steps are in [[Manage roles with RBAC]].

## Errors, security, and deferred work

Errors: `rbac.ErrInvalid` (`auth.rbac.invalid_request`), `rbac.ErrPolicy`
(`auth.rbac.policy_failed`, generic public message), `rbacprovider.ErrInvalidConfig`
(`auth.rbac.invalid_config`), `rbacprovider.ErrNotInitialized`
(`auth.rbac.not_initialized`), `rbacprovider.ErrDisabled`
(`auth.rbac.disabled`), plus the `policy.sql.*` errors above and canonical
`unauthorized`/`forbidden` denials. Public errors never include roles, subjects,
effects, policy rows, or backend details.

Observability: auth guards attach principal ID to log/error correlation; one
boundary report carries request/trace/principal fields. No automatic
`security.denied` audit event or policy-mutation audit log is emitted;
applications may emit their own from error reporters/middleware. No secrets or
policy rows belong in logs, `Principal.Attributes`, or public payloads.

Deferred work from doc-16 §13 (explicit non-goals for this slice): RBAC admin
HTTP UI, Lua/REPL RBAC module, role hierarchy edge policy/ABAC expressions,
tenant-scoped roles, list/query filtering and field-level policy, policy
caching/distributed invalidation, CLI management polish, MCP/actor/queue
principal propagation, automatic `security.denied` events; JWT/JWKS, API-key,
OAuth/OIDC guards, self-registration/change-password/reset/email verification/
remember-me/2FA/logout-all/distributed throttle; browser auth acceptance tests,
CORS/CSRF/authority edge hardening, trusted-proxy/TLS guidance, env-file
encryption, crypt Lua/CLI encrypt-decrypt and key re-encryption jobs; event-bus
hardening, actor runtime/principal propagation, distributed session/cache
drivers, and introspection of auth resources/OpenAPI error catalog.

## References

- GoDoc: [`hex/auth/rbac`](https://pkg.go.dev/github.com/jordanbrauer/hex/auth/rbac),
  [`hex/auth/rbac/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/auth/rbac/provider),
  [`hex/policy/sql`](https://pkg.go.dev/github.com/jordanbrauer/hex/policy/sql)
- ADR-0037 (`docs/adr/0037-auth-sessions-guards-and-typed-authorization.md`),
  ADR-0011 (`docs/adr/0011-policy-wraps-casbin.md`), doc-16 §6/§13/§17
- Tests: `auth/rbac/rbac_test.go`, `auth/rbac/provider/*_test.go`,
  `policy/sql/*_test.go`, `cmd/hex/app/command/make/auth_test.go`,
  `cmd/hex/app/command/make/testdata/auth/generated_rbac_test.go`,
  architecture boundary tests in `auth/`, `auth/rbac/`, `auth/rbac/provider/`,
  and `policy/sql/`
- Related: [[Manage roles with RBAC]], [[Auth]], [[Policy]],
  [[Model authorization]], [[Threat model and security checklist]]
