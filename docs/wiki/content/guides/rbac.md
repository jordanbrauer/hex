---
title: Manage roles with RBAC
summary: "Use the optional managed RBAC path: scaffold --rbac, neutral authz_rules migrations, hex/auth/rbac over hex/policy, typed Option A abilities with Go ownership, role/permission CLI commands, guard enrichment, reload, and migration from custom role claims."
aliases: [rbac guide, rbac management guide, role management, authz_rules guide, managed rbac]
tags: [guides, security, auth]
owner: "@jordanbrauer"
verified_until: 2027-06-18
---

# Manage roles with RBAC

Hex auth is role-free by default: the generated `User` has no roles column,
there is no `user_roles` table and no `--roles` flag. Simple role claims belong
to your application or IdP (`Principal.Roles`, checked with `auth.AnyRole`,
`auth.AllRoles`, or typed Go policies).

When an app needs dynamically managed roles and permissions, add the optional
managed RBAC path with `--rbac`. It keeps typed `auth.Authorizer` abilities as
the single enforcement spine (Option A), stores rules in a neutral
`authz_rules` table, and uses `hex/policy` (Casbin) as the engine behind
`hex/auth/rbac`. The exact API is in [[RBAC management]]; the underlying
policy wrapper is [[Policy]].

## Scaffold managed RBAC

`--rbac` requires `--auth` and a configured database (SQLite or Postgres):

```sh
hex init myapp --auth --rbac --yes
# or, inside an existing web project:
hex make auth --rbac
```

`hex make auth --rbac` upgrades an existing auth scaffold: it wires the RBAC
provider before `provider.Auth()` and adds the RBAC CLI mounts without
duplicating providers, migrations, or existing auth files. Use
`--guard session` (default), `--guard basic`, or `--guard file`; all three
guards enrich roles when RBAC is enabled. `--guard file` also needs a database
with `--rbac` because the policy store lives in `authz_rules`. `--rbac` without
`--auth`, or without a database, fails during preflight without writing files.

Generated additions on top of the normal auth scaffold:

| Path | Purpose |
|---|---|
| `database/migrations/<ts>_create_authz_rules.{up,down}.sql` | Neutral `authz_rules` table copied from `hex/policy/sql` for the app's dialect. |
| `app/provider/rbac.go` | `provider.RBAC()` wiring `hex/auth/rbac/provider` with namespace `auth.rbac`. |
| `config/auth.toml` | Adds `[rbac] enabled = true` and `dialect = ""` under the auth config namespace. |
| `app/provider/config.go` | Adds `rbacprovider.Configs()` to the config sources. |
| `app/provider/auth.go` | Uses `rbac.Named`, `rbac.Collection`, `rbac.Authorize`, and `rbac.Require` inside typed abilities; ownership checks stay in Go. |
| `app/command/rbac/root.go` | Mounts `myapp rbac assign/remove/grant/revoke/list` persisted through `authz_rules`. |

Run the scaffolded app:

```sh
cd myapp
go mod tidy
printf 'secret\n' | go run . user create --email alice@example.com --password-stdin
go run . rbac grant admin users manage
go run . rbac assign <alice-id> admin
go run . serve
```

`myapp rbac list <alice-id>` shows `roles: admin` and `allow users manage`.
Denied checks return canonical `forbidden` (403), anonymous checks `unauthorized`
(401), and missing routes/resources `not_found` (404).

## Neutral storage and migrations

`hex/policy/sql` implements the `policy.Adapter` contract over the `*sql.DB`
bound by `hex/db`. Rules live in `authz_rules`:

```sql
CREATE TABLE IF NOT EXISTS authz_rules (
    kind    TEXT NOT NULL CHECK (kind IN ('grant', 'role')),
    subject TEXT NOT NULL,
    object  TEXT NOT NULL,
    action  TEXT NOT NULL DEFAULT '',
    effect  TEXT NOT NULL DEFAULT '',
    CONSTRAINT authz_rules_unique UNIQUE (kind, subject, object, action, effect)
);
```

- `kind = 'role'` maps to a Casbin `g` row (`subject` gets `object` role, which
  also enables role-to-role hierarchy); `action` and `effect` stay empty.
- `kind = 'grant'` maps to a Casbin `p` row (`subject` has `object` resource,
  `action` action, `effect` `allow` or `deny`).
- The schema never creates or names `casbin_rule`, `ptype`, or `v0..v5`
  columns. Casbin is an implementation detail under `hex/policy`; replacing the
  engine does not reshape app migrations.
- The embedded SQLite and Postgres up/down migrations are returned by
  `policysql.MigrationSQL(dialect)`; the generator copies the matching pair
  into `database/migrations/`. `policysql.Migrate` executes the same idempotent
  up statement for tests and tooling.
- `authz_rules` is app-owned data: back it up, review manual SQL changes like
  policy code, and apply the migration before booting the RBAC provider. The
  provider never creates tables or runs migrations.
- `SavePolicy` replaces all rows in one transaction; incremental
  `AddPolicy`/`RemovePolicy`/`RemoveFilteredPolicy` calls validate first and
  return canonical errors (`policy.sql.invalid_rule`, `policy.sql.exists`,
  `policy.sql.corrupt`, `policy.sql.store_failed`). Corrupt stored rows fail
  closed on load/reload.

## Casbin boundary

Casbin remains under `hex/policy` only:

- `hex/policy` is the thin Casbin wrapper (`policy.Enforcer`, constructors,
  memory/file/FS adapters and the read-only Lua `policy` module).
- `hex/policy/sql` is the neutral SQL adapter over `hex/db`; it maps neutral
  rows to Casbin `p`/`g` internally.
- `hex/auth/rbac` is the transport-free RBAC service over `hex/policy`; it
  imports only the standard library plus `hex/auth`, `hex/errors`, and
  `hex/policy` — never Casbin directly, HTTP, sessions, models, providers, or
  generators.
- `hex/auth/rbac/provider` wires config, `hex/db`, `hex/policy/sql`, and
  `hex/auth/rbac` together. There is no second policy store, enforcer, wrapper,
  DSL, or provider.

`hex/auth` core has no Casbin dependency at all. The read-only Lua `policy`
module can answer policy/role questions; there is no Lua/REPL RBAC management
module (deferred).

## Enable the provider manually

Register config, database, RBAC, then auth so auth guards resolve the RBAC
enricher:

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

`rbac.toml` defaults `enabled = true` and `dialect = ""` (derives from
`database.driver`, SQLite fallback). With the provider's default namespace the
config keys are `rbac.enabled`/`rbac.dialect`; the generated app registers
`provider.RBAC()` with namespace `auth.rbac`, so the keys in `config/auth.toml`
under `[rbac]` are `auth.rbac.enabled`/`auth.rbac.dialect`.
`HEX_RBAC_ENABLED` and `HEX_RBAC_DIALECT` override config; invalid values fail
Boot with `auth.rbac.invalid_config`. Disable managed RBAC with `enabled = false`
(or `HEX_RBAC_ENABLED=false`): the provider skips database/enforcer resolution,
component bindings return `auth.rbac.disabled`, and custom `Principal.Roles`
claims stay untouched.

Lifecycle:

- **Register** installs lazy singleton closures only (no I/O, no
  `container.Make`, no goroutine).
- **Boot** resolves config/database, constructs the neutral SQL adapter and RBAC
  Enforcer/Service/Enricher, loads `authz_rules`, and binds `rbac`,
  `rbac.config`, `rbac.service`, `rbac.enricher`, and `rbac.enforcer`.
  Missing database or table fails Boot and leaves no partial bindings.
- **Reload** reloads rules in place on the existing enforcer when database and
  dialect are unchanged, preserving Service/Enricher identity and auth guard
  wiring; otherwise it builds a replacement transactionally and keeps the
  previous services on failure.
- **Shutdown** clears state and cached bindings without closing the shared
  database; later resolution returns `auth.rbac.not_initialized`.

## Keep authorization typed (Option A)

Typed `auth.Authorizer` / `CollectionAbilities[T]` / `ResourceAbilities[T]` /
named abilities remain the single enforcement spine. RBAC answers
role/permission questions *inside* typed ability callbacks; it never replaces
or bypasses `auth.Authorizer`, and missing abilities or a missing Authorizer
still deny.

```go
authorizer, err := auth.NewAuthorizer(
	auth.Collection[Widget](auth.CollectionAbilities[Widget]{
		"viewAny": rbac.Collection("widget", "list"),
	}),
	auth.Resource[Widget](auth.ResourceAbilities[Widget]{
		auth.AbilityUpdate: func(ctx context.Context, p auth.Principal, w *Widget) error {
			if w.OwnerID != p.ID {
				return auth.Deny(auth.AbilityUpdate, w) // ownership stays Go
			}

			return rbac.Authorize(ctx, p, "widget", "update")
		},
	}),
	auth.Define("reports.export", rbac.Named("reports", "export")),
)
```

Helpers: `rbac.Allow`/`rbac.Collection` for collection abilities, `rbac.Named`
for named abilities, `rbac.Resource[T]` for resource abilities, and
`rbac.Authorize`/`rbac.Require` for imperative checks inside custom callbacks.
They read the RBAC Service installed in request context by the guard/provider;
if no Service is installed they fail closed with canonical `forbidden` for
authenticated principals and `unauthorized` for anonymous ones.

Ordering is unchanged from [[Model authorization]]: load the resource first
(404 when missing), then check ownership/authorization (anonymous 401, denied
403). The model dispatcher checks collection/named abilities and defers defined
resource abilities to controllers or `authhttp.Can` guards.

## Naming, wildcards, effects, and hierarchy

- Subjects and roles are principal IDs or role names (for example `user-uuid`,
  `admin`, `role:editor`). Grants use a resource and action pair (for example
  `widget` / `publish`, `users` / `manage`).
- Names must be non-empty, have no surrounding whitespace, and contain no
  comma, whitespace, or control characters. Wildcards are accepted only as the
  exact token `*` for grant resource/action; wildcard subjects, roles, and
  partial wildcards such as `wid*` return `auth.rbac.invalid_request`.
- `Grant` requires explicit `EffectAllow` (`allow`) or `EffectDeny` (`deny`).
  A `deny` rule wins over any matching `allow`; `Revoke` removes one effect or
  all effects for the triple.
- Role hierarchy is direct or transitive via `AssignRole(role, parentRole)`;
  `Roles` and `Permissions` return effective inherited entries sorted
  deterministically. Self-assignment and cycles return `auth.rbac.invalid_request`.
- Mutations are idempotent where sensible: assigning an existing role,
  removing an absent role, duplicate grants, and revoking absent grants succeed
  without error. New grants/roles persist through the adapter immediately and
  are visible to the shared enforcer.

## Manage roles with the app CLI

The generated app exposes local management commands over the same `rbac.Service`
and `authz_rules` store:

| Command | Effect |
|---|---|
| `myapp rbac assign <subject> <role>` | Assign a role to a user ID or another role (hierarchy). Prints `assigned role <role> to <subject>`. |
| `myapp rbac remove <subject> <role>` | Remove the direct assignment (idempotent). |
| `myapp rbac grant <subject> <resource> <action> [--effect allow\|deny]` | Grant an explicit allow (default) or deny permission. `--effect` must be `allow` or `deny`. |
| `myapp rbac revoke <subject> <resource> <action> [--effect allow\|deny]` | Revoke one effect or all effects for the triple. |
| `myapp rbac list <subject>` | Print effective roles and sorted permissions. |

```text
$ myapp rbac assign 018f... admin
assigned role admin to 018f...
$ myapp rbac grant admin users manage
granted allow users:manage to admin
$ myapp rbac grant admin users manage --effect deny
granted deny users:manage to admin
$ myapp rbac list 018f...
roles: admin
permissions:
  allow users manage
  deny users manage
$ myapp rbac revoke admin users manage --effect deny
revoked users:manage from admin
$ myapp rbac remove 018f... admin
removed role admin from 018f...
```

The CLI is trusted local tooling, like a migration or REPL command: it has
full authority to change policy rows and prints role/permission data to the
operator. Do not expose it over the network. Changes made with `Service` or the
CLI persist through `authz_rules`; external SQL edits become visible after
`Reload`/`LoadPolicy`.

## Guards, enrichment, and custom providers

When RBAC is enabled it is the single authoritative role source. The provider
binds `rbac.enricher`; `hex/auth/provider` wraps custom, session, basic, and
file providers so every `FindByID`/`Authenticate` result has
`Principal.Roles` replaced with RBAC effective roles (direct + inherited,
sorted). Stale custom/IdP claims are dropped, anonymous principals receive no
roles, and the RBAC Service is installed in request context after login or
guard authentication. `Reload` keeps the enforcer/service/enricher identities
so live auth guards see updated roles/permissions on the next request.

Custom providers and IdPs still plug in through `UserProvider[T]` /
`PasswordProvider[T]` (or a Boot-time `Factory` / `FileMapper`). Without RBAC,
map roles from a custom database, JWT/IdP claims, or file options into
`Principal.Roles` and use typed policies such as `auth.AnyRole("admin")`.
With RBAC enabled, the provider should return the principal identity (and any
non-role attributes) and let the enricher supply roles from `authz_rules`; do
not maintain two role sources.

## Upgrade from custom role claims

1. Decide that RBAC is the single role source; stop writing/reading app-specific
   role columns or claims.
2. Run `hex make auth --rbac` (or add the same migration/provider/config/CLI
   files manually) and apply the `authz_rules` migration.
3. Import existing roles into `authz_rules` explicitly with
   `myapp rbac assign <user-id> <role>` and `myapp rbac grant <role> <resource>
   <action>`, or with a one-time SQL migration reviewed like policy code.
4. Replace `auth.AnyRole`/`AllRoles` checks in typed abilities with
   `rbac.Authorize`/`rbac.Require` or the `rbac.Allow`/`Collection`/`Named`/
   `Resource` helpers, keeping ownership and domain checks in Go.
5. Remove the custom role column/claim mapping (or stop mapping it) and verify
   `Principal.Roles` on login matches `myapp rbac list <user-id>`. If a custom
   provider still returns legacy claims, the RBAC enricher replaces them; do
   not rely on both.
6. To roll back, disable the provider (`[rbac] enabled = false` or
   `HEX_RBAC_ENABLED=false`) and restore the application/IdP claim mapping;
   keep the `authz_rules` table until the migration is intentionally retired.

## Errors, logs, audit, and telemetry

- RBAC failures are canonical `hex/errors`: `auth.rbac.invalid_request`
  (`invalid_argument`), `auth.rbac.policy_failed` (`internal`, generic public
  message), `auth.rbac.invalid_config`, `auth.rbac.not_initialized`, and
  `auth.rbac.disabled`. Denials are canonical `unauthorized` (401) or
  `forbidden` (403).
- RBAC denial errors carry only safe `action` and `resource` attributes — never
  roles, subjects, effects, policy rows, or backend details. `auth.Deny` remains
  limited to `action`, `resource_type`, and `resource_id`.
- HTTP renders the shared `application/problem+json` envelope; Lua gets the
  structured error table; MCP/CLI project the same canonical error. Auth guards
  attach the principal ID to log/error correlation so one boundary report
  carries request/trace/principal fields without putting identities, roles,
  passwords, or policy rows in public payloads.
- Automatic `security.denied` audit notifications/events are **not** emitted by
  core auth/RBAC; apps that need audit trails emit them from an error reporter
  or middleware using the authenticated principal and canonical error attrs.
  Policy mutations (CLI/service) are not audit-logged automatically.

## Threat model and deferred work

Managed RBAC controls, residual risks, and the security checklist live in
[[Threat model and security checklist]]. In short: keep `authz_rules` and
migrations reviewed, restrict the management CLI to trusted local operators,
keep authorization typed with explicit default deny, and never expose policy
details in public errors.

Deferred work from doc-16 §13 remains out of scope and continues to use the
same seams:

- **RBAC/managed authorization:** admin HTTP UI, Lua/REPL RBAC management
  module, role hierarchy edge policy and ABAC expressions, tenant-scoped roles,
  list/query filtering and field-level policy, policy caching/distributed
  invalidation, CLI management polish, MCP/actor/queue principal propagation,
  and automatic `security.denied` audit events.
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
  resources/OpenAPI error catalog. Trusted Lua policy (decision-6) is unchanged
  with no sandboxing.

Related: [[RBAC management]], [[Authorize requests with auth]], [[Auth]],
[[Policy]], [[Model authorization]], [[Threat model and security checklist]].
