---
id: decision-24
title: >-
  Authorization core: principals, HRNs, resource registry and boundary
  enforcement
date: '2026-12-07T22:10:00Z'
status: superseded
---

> **Superseded by [decision-30](decision-30%20-%20Auth-sessions-guards-typed-policies-optional-RBAC-CSRF-and-crypto.md) / ADR-0037.**
> The HRN/resource-registry direction below is historical; no HRN layer is implemented.


## Context

`hex/policy` wraps Casbin (ADR-0011) and exposes a read-only Lua surface
(TASK-109), but the framework has no authentication and no notion of a
resource. `TASK-14` (session management for `hex/web`) is still a deferred
m-1 ticket; there is no `Principal`, no session/JWT middleware, and no
request identity. Policy decisions are `(subject, object, action)` strings
with no framework-owned object model.

Introspection is growing in parallel: Lua module descriptors (decision-18),
CLI source data (`hex.1`), planned OpenAPI operations (decision-17), the
site graph (decision-22), and planned actors (decision-20). None of these
carry authorization semantics — knowing that a command, Lua function, route
or actor exists does not say who may use it or which instance it touches.
`container.List()` exposes binding names only, not capabilities.

Owner direction (2026-12-07): bake user authorization into the framework,
compatible with a future authentication mechanism, using the introspection
surface to target "resources" active in the application. This may require a
Hex Resource Name (HRN) and borrows the resource/action/policy shape of
Phoenix/Ash — but it must not become an ORM rewrite.

## Proposed direction (draft — not yet accepted)

Four layers, with authorization enforced at the framework's edges:

1. **Authentication seam.** `authn.Principal` (opaque ID, roles/scopes,
   attributes) carried in `context.Context`; a system principal for
   CLI/Lua/admin; later adapters for sessions (TASK-14), JWT and API keys.
   Authorization must not care how the principal was established.
2. **HRN + resource registry.** A stable Hex Resource Name (e.g.
   `hrn:app:order:123`, collections as `...:order:*`) and a registry mapping
   kind -> descriptor, actions, ID scheme, resolver (`HRN -> instance /
   attributes`) and ownership/policy metadata. Descriptors are
   storage-agnostic; a DB/actor/HTTP adapter supplies resolution later.
3. **Authorization facade.** `authz.Authorize(ctx, principal, action, hrn)`
   (plus list/filtered authorization later) over Casbin initially, with
   default deny and resource-scoped ownership/ABAC checks. Keep Casbin as
   the engine (ADR-0011) until a second engine is justified; do not invent a
   policy DSL yet.
4. **Boundary adapters.** Every transport maps to `(action, HRN)`: HTTP
   operations, CLI commands, Lua module functions (descriptor metadata),
   MCP tools, and actors (`tell`/`request`/`stop`/`inspect` against an actor
   HRN). CLI/REPL run as a system principal by default; HTTP needs a real
   principal first.

Actors are resources with lifecycle/actions, so they fit the same HRN and
policy model, but authorization must not depend on the actor runtime.

### Phases

1. Decision + ADR: `Principal`, HRN format, resource descriptor and
   default-deny boundary contract. Explicitly out of scope: ORM,
   changesets, relationship graphs.
2. `hex/authz` + `hex/resource`: principal context, HRN type, registry,
   Casbin facade, system principal; one real resource kind and one enforced
   transport as the proof.
3. Adapters: HTTP/model actions, CLI commands, Lua descriptor metadata,
   MCP tools; actor HRNs when decision-20 lands.
4. Introspection integration: decision-22/23 manifests include resources,
   actions and HRNs so generated docs show and link them.
5. Only then: DB-backed resolvers, list filtering, field-level policy, and
   any ORM-ish resource generation.

## Open questions

- **HRN syntax and lifecycle:** scheme (`hrn:` vs URI), namespace/tenant,
  kind hierarchy, instance IDs, collection wildcards, versioning, stability
  across restarts, and how to avoid collisions with user data.
- **Principal shape:** ID/roles/attributes only, or typed claims? How do
  anonymous, system, service and impersonated principals differ?
- **Policy semantics:** RBAC vs ABAC, ownership, deny/allow precedence,
  field-level policy, list filtering (fetch-then-filter vs push-down),
  caching, and whether Casbin's model DSL is sufficient or a typed policy
  API is needed.
- **Authentication sequencing:** does this wait for TASK-14/JWT, or ship
  with only a system principal and declare HTTP enforcement out of scope
  until authn exists?
- **Resource descriptors:** which existing surfaces get descriptors first
  (HTTP operations, CLI commands, Lua modules, container bindings, actors)?
  How are actions named and versioned?
- **Introspection boundary:** descriptors describe resources/actions;
  policies decide access. Generated docs must not imply that listing a
  resource grants it.
- **Actor integration:** per-message authorization vs boundary
  authorization; message sender principal propagation; admin/REPL actor
  controls.
- **Multi-tenancy:** tenancy in the HRN namespace vs principal attributes;
  cross-tenant access rules.
- **Performance:** resolving HRNs on every check, caching, batch/list
  authorization, and DB push-down.
- **ORM boundary:** what (if anything) of Ash's resource/relationship/
  changeset model is in scope beyond descriptors and resolvers?
- **Security/audit:** default deny, logging/audit of decisions, test matrix
  per boundary, and failure behavior (fail closed).

## Consequences

- No code or tickets land from this record yet; it is a direction to settle
  after the current Lua/OpenAPI/introspection work and authentication seam.
- When accepted, work splits into: principal/authn seam, HRN + registry,
  Casbin facade, boundary adapters, introspection integration, then DB/actor
  resolvers and list/field policy.
- `hex/policy` remains the engine underneath; TASK-109's read-only Lua
  surface stays valid. `TASK-14` becomes relevant to the HTTP path.
- The framework gains a transport-independent authorization story without
  committing to a full ORM or Ash-sized resource framework.
