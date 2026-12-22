---
title: Policy
summary: "Casbin authorization in hex: models, memory/file/FS adapters, construction, enforce and role queries, the provider, the read-only Lua module, and failure semantics."
aliases: [policy, hex/policy, authorization, authorisation, authz, casbin, rbac, abac, acl, access control, enforcer, policy model, policy adapter]
tags: [reference, security]
verified_until: 2027-06-08
infobox:
  package: "`hex/policy`"
  provider: "`hex/policy/provider`"
  lua: "`policy` module (`hex/policy/lua`)"
  related: "[[Providers]], [[Container]], [[Lua bindings]], [[Model]]"
---

# Policy

`hex/policy` is a thin wrapper around
[Casbin](https://github.com/casbin/casbin) v2 for application authorization.
Casbin evaluates an access decision by combining a **model** — a small DSL that
declares the request shape, policy rows, role definitions, matcher, and effect —
with an **adapter** that stores the policy rows. One engine covers ACL, RBAC,
ABAC, RESTful, and hybrid models; the model file decides which one you get.

The wrapper adds type aliases and constructors, not a second authorization
language. `policy.Enforcer` is Casbin's `SyncedEnforcer`, so the full upstream
API is available through the alias. See ADR-0011
(`docs/adr/0011-policy-wraps-casbin.md`) for why hex wraps Casbin rather than
rolling its own.

The word **model** here is Casbin's model DSL file, not a [[Model|hex domain Model]]. Casbin models and policies are independent of the model/action layer's
own policy seam (`model.WithPolicy`, `model.Policy`, `model.PolicyRequest`),
which runs after action validation and before hooks/transactions with no
principal attached. An app can use either or both; see [[Model]] for the action
pipeline seam.

For managed RBAC roles, permissions, wildcard/effect rules, and role
enrichment over this wrapper, use `hex/auth/rbac` (see [[RBAC management]] and
[[Manage roles with RBAC]]). It wraps `policy.Enforcer` rather than adding a
second engine. For a ready-wired
application slice, `hex/auth/rbac/provider` contributes `auth.toml`/`auth.cue` (`[rbac]`)
defaults, constructs the `hex/policy/sql` adapter over the bound `hex/db`
connection, loads `authz_rules`, binds the RBAC Service/Enricher, and reloads
rules in place on `Reload` without creating duplicate enforcers.

## When to use it

- To answer “may subject *X* perform action *Y* on object *Z*?” in an HTTP
  handler, queue consumer, CLI command, or Lua script.
- To keep role membership in policy rows (`g, alice, admin`) instead of
  scattering `if user.Role == "admin"` checks through the app.
- To ship a baseline policy set inside the binary with `embed.FS`, or to edit a
  CSV file during development.
- To let a script ask authorization questions without letting it rewrite the
  rules — the Lua module is read-only.

hex/policy is **authorization, not authentication**. Proving an identity
(sessions, OAuth, tokens, passwords) stays in the application; the policy layer
starts once the request already has a trusted subject.

## The mental model

```text
Model (static DSL)                  Adapter (storage)
  request_definition                  memory  (in-process, writable)
  policy_definition          +        file    (CSV, writable on SavePolicy)
  role_definition                     fs      (embedded CSV, read-only)
  policy_effect
  matchers
        └───────────────┬───────────────┘
                     Enforcer
        Enforce(request...) -> (allowed bool, err error)
```

A model is code-shaped configuration: it names the request and policy fields and
defines the matcher that compares them. A policy row fills in the values. For a
classic RBAC model the request is `(sub, obj, act)`, the policy rows look like
`p, admin, /data, read`, and the role links look like `g, alice, admin`.

`policy.New*` parses the model and **loads the adapter's policies immediately**,
so a successfully constructed Enforcer is ready to enforce. The model is loaded
at construction; reloading it is a deliberate `LoadModel` call. Policies are the
part you normally change.

## Model and policy files

A model is usually stored as a `.conf` file and a policy set as a `.csv` file.
Both are real files in a hex app — checked into the repository and embedded, or
mounted at runtime — not inline Go string literals.

`rbac.conf`:

```ini
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act
```

`policy.csv`:

```text
p, admin, /data, read
p, admin, /data, write
p, viewer, /data, read

g, alice, admin
g, bob, viewer
```

The model file is what makes this RBAC: `g` declares role inheritance and the
matcher calls `g(r.sub, p.sub)` to walk it. Remove `[role_definition]` and use
`r.sub == p.sub` for a plain ACL; change the matcher and request shape for ABAC
or a RESTful model. The adapter never interprets the model — it only supplies
rows.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Enforcer` | `type Enforcer = casbin.SyncedEnforcer` | The Casbin engine. `Enforce`, `AddPolicy`, `RemovePolicy`, `GetRolesForUser`, `LoadPolicy`, `SavePolicy`, and the rest of Casbin's surface. |
| `Model` | `type Model = casbinmodel.Model` | A parsed model. Most callers pass a string/path/FS instead of building one. |
| `Adapter` | `type Adapter = casbinpersist.Adapter` | Casbin's storage interface. Implement it for SQL, Redis, or another backend. |
| `New` | `func New(m Model, a Adapter) (*Enforcer, error)` | For an already-parsed model. Rejects a nil model or adapter and loads policies. |
| `NewFromString` | `func NewFromString(source string, adapter Adapter) (*Enforcer, error)` | Parses a model from source. Use with `//go:embed` bytes or a generated string. |
| `NewFromFile` | `func NewFromFile(path string, adapter Adapter) (*Enforcer, error)` | Reads the model from the filesystem. |
| `NewFromFS` | `func NewFromFS(f fs.FS, modelPath string, adapter Adapter) (*Enforcer, error)` | Reads the model from an `fs.FS`, typically an embedded one. |
| `NewMemoryAdapter` | `func NewMemoryAdapter() Adapter` | Empty in-process adapter. |
| `NewMemoryAdapterWithPolicies` | `func NewMemoryAdapterWithPolicies(rows [][]string) Adapter` | In-process adapter seeded with rows such as `{"p", "alice", "/data", "read"}`. |
| `NewFileAdapter` | `func NewFileAdapter(path string) Adapter` | Casbin's CSV file adapter. Reads at construction; writes only through `SavePolicy`. |
| `NewFileAdapterFS` | `func NewFileAdapterFS(f fs.FS, path string) Adapter` | Read-only adapter over an `fs.FS` (usually embedded). |

Every constructor calls `LoadPolicy()` before returning. A missing model file, a
malformed model, or a missing policy file is therefore a construction error, not
a surprise on the first request.

## Adapters

| Constructor | Backing store | `AddPolicy` / `RemovePolicy` | `SavePolicy` | Typical use |
|---|---|---|---|---|
| `NewMemoryAdapter` | Process memory, initially empty | Mutate the in-process rows | Replaces the rows from the model | Tests, single-process apps that manage rules at runtime |
| `NewMemoryAdapterWithPolicies(rows)` | Process memory, seeded | Same | Same | Bootstrapping a small rule set in code |
| `NewFileAdapter(path)` | Casbin CSV file | Update the in-memory model only; the file is **not** rewritten | Writes the full CSV | Development, Git-versioned policies, a single writer |
| `NewFileAdapterFS(f, path)` | Embedded/read-only `fs.FS` | Return `policy: fs adapter is read-only` | Returns the same error | Shipping immutable baseline policies in the binary |
| `policysql.New(db, opts)` (`hex/policy/sql`) | Neutral `authz_rules` SQL table | Insert/delete neutral rows (transactional) | Replace all rows in one transaction | Shared multi-process RBAC rules on SQLite or Postgres |

The file adapter deserves one rule: calling `AddPolicy` or `RemovePolicy` on a
file-backed Enforcer changes the in-memory model and returns `nil`, but Casbin's
file adapter does not implement incremental persistence. The CSV on disk changes
only when you call `enf.SavePolicy()`; a process that exits first loses the
change. The embedded FS adapter is stricter — it rejects writes outright, which
is the point of embedding a baseline.

The memory adapter is per process. Two instances of the app do not share
policies, and two Enforcers in one process do not share them either. For a
policy set that must be consistent across a fleet, implement `Adapter` over a
database and coordinate writes there; an in-process mutex cannot do that for
you.

## SQL adapter (`hex/policy/sql`)

`hex/policy/sql` implements `policy.Adapter` over a `*sql.DB` using goqu for
query building and stores rules in a neutral `authz_rules` table with columns
`kind`, `subject`, `object`, `action`, and `effect`, plus a uniqueness
constraint over all five. The schema
never uses Casbin's `casbin_rule` table, `ptype`, or `v0..v5` column names;
Casbin's `p` rows map to `kind = 'grant'` (effect `allow` or `deny`) and
grouping `g` rows map to `kind = 'role'` (empty action/effect). A grant without
an explicit effect is stored as `allow`.

```go
conn, err := db.Open(ctx, db.Config{Driver: "sqlite", DSN: dsn})
if err != nil {
	return err
}
if err := policysql.Migrate(ctx, conn, policysql.SQLite); err != nil {
	return err
}

store, err := policysql.New(conn, policysql.Options{Dialect: policysql.SQLite})
if err != nil {
	return err
}
enf, err := policy.NewFromString(rbacModel, store)
```

The package ships embedded raw up/down migrations for SQLite and Postgres.
`MigrationSQL(dialect)` returns them for an app-owned migration file, while
`Migrate` executes the idempotent up statement directly for tests and tooling.
`LoadPolicy` re-reads the table on every call, so `enf.LoadPolicy()` is the
reload path; `SavePolicy` validates first and replaces the table inside one
transaction. `AddPolicy`/`RemovePolicy`/`RemoveFilteredPolicy` validate rules
and return canonical `hex/errors` sentinels (`ErrInvalidConfig`,
`ErrInvalidRule`, `ErrUnsupportedPolicy`, `ErrCorrupt`, `ErrExists`,
`ErrStore`). `Store.List(ctx, Filter)` provides neutral row listing with
wildcard filter fields and reports malformed stored rows as `ErrCorrupt`.

## Constructing an Enforcer

From an embedded filesystem — the usual production shape:

```go
//go:embed policy/rbac.conf policy/policy.csv
var files embed.FS

enf, err := policy.NewFromFS(files, "policy/rbac.conf",
	policy.NewFileAdapterFS(files, "policy/policy.csv"))
if err != nil {
	return err
}
```

From a string, when the model is generated or assembled by the app:

```go
enf, err := policy.NewFromString(modelSource, policy.NewMemoryAdapterWithPolicies([][]string{
	{"p", "alice", "/data", "read"},
}))
```

From a path, for a policy file mounted by the deployment:

```go
enf, err := policy.NewFromFile("/etc/myapp/rbac.conf", policy.NewFileAdapter("/etc/myapp/policy.csv"))
```

Use the filesystem path form only when the file is expected to change between
deployments; embedding is simpler and makes the policy set part of the build.

## Enforcing and querying

`Enforce` takes the model's request definition in order. With the RBAC model
above that is three strings; an ABAC model may take a struct, and a RESTful
model may take method and path. The model decides the arity and types.

```go
allowed, err := enf.Enforce("alice", "/data", "read")
if err != nil {
	return err
}

if !allowed {
	return echo.ErrForbidden
}
```

A **denial is not an error**: `allowed == false` with `err == nil` means the
policy engine evaluated the question and said no. An `err != nil` means the
question could not be evaluated — usually an argument count that does not match
the model's request definition, or a matcher failure. Always check both.

Role queries come from Casbin and are the reason to keep role links in the
model:

```go
roles, err := enf.GetRolesForUser("alice") // ["admin"]
if err != nil {
	return err
}

isAdmin, err := enf.HasRoleForUser("alice", "admin")
if err != nil {
	return err
}

fmt.Println(roles, isAdmin)
```

`GetRolesForUser` and `HasRoleForUser` accept an optional domain for a
domain-scoped model (`g = _, _, _`). Omit it for an unscoped model. Policies and
role links can be read and changed with Casbin's API — `GetPolicy`,
`AddPolicy`, `RemovePolicy`, `AddRoleForUser`, `RemoveFilteredPolicy`, and so
on. Those methods are also what the tests exercise.

## The service provider

`hex/policy/provider` builds the Enforcer from Go values, binds it into the
[[Container]], and installs the Lua module. The model and adapter are Go values
rather than config keys because they are usually `embed.FS` references that
belong to the application.

| Field | Meaning |
|---|---|
| `Binding` | Container name for the Enforcer. Defaults to `"enforcer"`. |
| `ModelSource` | Model DSL as a string. Highest precedence. |
| `ModelPath` | Filesystem path to a `.conf` model. |
| `ModelFS` + `ModelFile` | An `fs.FS` and the model's path within it. |
| `Adapter` | Required. `policy.Adapter` — memory, file, FS, or a custom implementation. |

Model-source precedence is `ModelSource` → `ModelPath` → `ModelFS` + `ModelFile`.
Missing all three, or a nil `Adapter`, fails `Register` with a provider error.
`Register` constructs the Enforcer (reading the model and loading policies) and
binds it as a singleton; there is no `Boot` or `Shutdown` work. A bad model or
adapter therefore fails the boot before any provider's `Boot` runs.

The Lua module is installed only when a shared `*hex/lua.Environment` is bound
under `"lua"`. An app that never scripts still gets authorization; the missed
module is a silent no-op, not an error.

## The read-only Lua surface

`hex/policy/lua` exposes the Enforcer to scripts as the `policy` module:

| Function | Returns | Notes |
|---|---|---|
| `policy.enforce(request...)` | `(boolean, any)` | The request arguments are the model's request definition, in order. |
| `policy.roles_for_user(user, domain?)` | `({string}, any)` | Array table of role names; empty when the user holds none. |
| `policy.has_role(user, role, domain?)` | `(boolean, any)` | Only a failed query returns `(nil, errTable)`; a missing role is `(false, nil)`. |

```lua
local policy = require("policy")

local allowed, err = policy.enforce("alice", "/data", "read")
if err ~= nil then
  error(err)
end

local roles, err = policy.roles_for_user("alice")
if err ~= nil then
  error(err)
end

local is_admin, err = policy.has_role("alice", "admin")
if err ~= nil then
  error(err)
end
```

Against the RBAC files above this prints `true`, `admin`, and `true`; asking
`policy.enforce("bob", "/data", "write")` returns `false` with no error.

The module is deliberately read-only. Scripts can answer questions and report
roles, but cannot add or remove policies or role links — those operations stay
Go-side on the `*policy.Enforcer` (`AddPolicy`, `RemovePolicy`,
`AddRoleForUser`, `SavePolicy`, …). That boundary means a script, plugin, or
REPL session cannot rewrite the application's authorization rules. Every
function follows the `(value, err)` convention (ADR-0026); see [[Lua bindings]].

## Failure modes and security notes

| Situation | Result |
|---|---|
| No policy rows | `Enforce` returns `false, nil`. The engine is default-deny at the policy level. |
| Request arity does not match the model | `Enforce` returns an error; do not treat it as a denial. |
| Nil model or adapter | `New` returns `policy: model is required` or `policy: adapter is required`. |
| Malformed model | Construction fails while parsing the DSL. |
| Missing model or policy file | Construction fails while reading/loading. |
| `AddPolicy` on a file adapter | Returns `nil`, updates memory, does not touch the CSV until `SavePolicy`. |
| `AddPolicy` on an FS adapter | Returns `policy: fs adapter is read-only`. |
| Two processes with file adapters | Each has its own in-memory model; writes can clobber each other on `SavePolicy`. |
| Concurrent enforcement in one process | `SyncedEnforcer` locks enforcement and policy mutation; share one Enforcer rather than building one per request. |

Authorization rules are security-relevant configuration: treat a policy file
like code, review changes, and keep the model and policy set inside the build
when they are not meant to be edited at runtime. The Enforcer trusts the model's
request definition — pass the authenticated subject, not a client-supplied
field, or the request will answer a different question than you intended.

## Example

```go
package main

import (
	"embed"
	"fmt"

	"github.com/jordanbrauer/hex/policy"
)

//go:embed rbac.conf policy.csv
var files embed.FS

func main() {
	enf, err := policy.NewFromFS(files, "rbac.conf",
		policy.NewFileAdapterFS(files, "policy.csv"))
	if err != nil {
		panic(err)
	}

	for _, q := range []struct{ sub, obj, act string }{
		{"alice", "/data", "read"},
		{"bob", "/data", "write"},
		{"eve", "/data", "read"},
	} {
		allowed, err := enf.Enforce(q.sub, q.obj, q.act)
		fmt.Printf("%s %s %s -> allowed=%v err=%v\n", q.sub, q.obj, q.act, allowed, err)
	}

	roles, err := enf.GetRolesForUser("alice")
	fmt.Println("alice roles:", roles, "err:", err)

	if _, err := enf.AddPolicy("mallory", "/data", "read"); err != nil {
		fmt.Println("add to embedded policy:", err)
	}

	mem, err := policy.NewFromFS(files, "rbac.conf", policy.NewMemoryAdapter())
	if err != nil {
		panic(err)
	}

	added, err := mem.AddPolicy("mallory", "/data", "read")
	allowed, _ := mem.Enforce("mallory", "/data", "read")

	fmt.Printf("memory add=%v err=%v enforce=%v\n", added, err, allowed)
}
```

```text
alice /data read -> allowed=true err=<nil>
bob /data write -> allowed=false err=<nil>
eve /data read -> allowed=false err=<nil>
alice roles: [admin] err: <nil>
add to embedded policy: policy: fs adapter is read-only
memory add=true err=<nil> enforce=true
```

Alice inherits `read` through `admin`; Bob is a `viewer`, so `write` is denied;
Eve has no role. The embedded adapter refuses the write, while the memory
adapter accepts it and immediately enforces the new row.

## Driver contract suite

`hex/policy/policytest` is the shared contract suite every policy adapter must
pass. Call `policytest.Run` from a black-box test with a factory that returns a
fresh adapter seeded with the supplied Casbin rule rows (for example `{"p",
"alice", "/data", "read"}` or `{"g", "alice", "admin"}`). Read-only adapters
pass `policytest.Options{ReadOnly: true}`:

```go
package myadapter_test

import (
	"testing"

	"github.com/jordanbrauer/hex/policy"
	"github.com/jordanbrauer/hex/policy/policytest"
)

func TestMyAdapter_satisfiesSharedContract(t *testing.T) {
	policytest.Run(t, func(t *testing.T, rows [][]string) policy.Adapter {
		return myadapter.NewWithRows(rows)
	}, policytest.Options{})
}
```

The suite exercises default deny without rules, RBAC allow/deny decisions,
deny-effect precedence, enforcement arity errors, `AddPolicy`/`RemovePolicy`,
`SavePolicy` reload, filtered removal, and read-only rejection of mutations.
`hex/policy` (memory, file, embedded read-only) and `hex/policy/sql` run it in
their own tests.

## References

- GoDoc: [`hex/policy`](https://pkg.go.dev/github.com/jordanbrauer/hex/policy)
- ADR-0011 (`docs/adr/0011-policy-wraps-casbin.md`) — the Casbin wrapper,
  adapter roadmap, and the fixture rule.
- Tests: `policy/policytest/policytest.go`, `policy/policy_test.go`,
  `policy/provider/provider_test.go`, `policy/sql/*_test.go`,
  `policy/lua/lua_test.go`,
  `auth/rbac/rbac_test.go`, `auth/rbac/provider/*_test.go`
- Guide: [[Deploy, observe and secure a hex app]] — the authorization
  boundary, authenticated-subject rule, and production security posture.
- Related: [[Providers]], [[Container]], [[Lua bindings]], [[Logging]], [[Model]],
  [[Auth]], [[RBAC management]], [[Manage roles with RBAC]]
