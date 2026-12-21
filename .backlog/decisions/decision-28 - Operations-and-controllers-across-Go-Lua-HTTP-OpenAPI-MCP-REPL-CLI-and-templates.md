---
id: decision-28
title: >-
  Operations and controllers across Go, Lua, HTTP/OpenAPI, MCP, REPL, CLI and
  templates
date: '2026-12-15T22:17:00Z'
status: superseded
---
> **Superseded by ADR-0029 (model and operation architecture) and doc-13.**
> Its open operation/controller framing is historical; no HRN or operation
> manifest is implemented as proposed here.

## Context

TASK-98 upgraded `hex/web` to Echo v5 and decision-17 accepted Huma on Echo v5
for generated OpenAPI. TASK-99 (the `hex/api` Huma wrapper), TASK-100 (custom
site API tab) and TASK-101 (Huma MCP evaluation) are still open.

While refreshing TASK-99 we found the draft framing too HTTP-centric: it treated
controllers as Echo handler structs and `hex/api` as a Huma wrapper. That does
not account for how hex is meant to be hackable or for the environments hex
already exposes:

- Go providers/container and typed application code;
- the shared `hex/lua` runtime, modules, plugins and REPL;
- directory-scoped `view/lua` template scripts;
- `site/lua` build hooks and `:::block` extensions;
- `hex/mcp`, which wraps `mark3labs/mcp-go` for custom tools and resources;
- generated Cobra commands and Lua plugins.

Algernon's model is instructive: HTTP handlers are functions in the same
scripting environment as templates and tools. Hex has no equivalent shared
invocation model today; HTTP, Lua/REPL, templates, CLI and MCP each expose
capabilities differently.

User direction already agreed during the TASK-99 discussion:

1. `hex/api` is package-only for now — no `api/provider` or `api.toml`;
2. Huma's docs UI/renderers are never exposed by hex; Huma owns only typed
   operations, validation and OpenAPI generation, with the spec defaulting to
   `/openapi.json`;
3. no auth layer is invented inside `hex/api`, but it must compose with Echo
   auth middleware and document security metadata;
4. implementation of TASK-99 is paused until the controller/operation model is
   settled holistically.

## Decision

Historical proposal (superseded by ADR-0029/doc-13): make the **operation** the
transport-neutral primitive, not the HTTP controller.

- An operation is a callable application capability with stable identity,
  metadata (description, tags, errors, security documentation), an input/output
  contract, and an implementation that may be Go-backed or Lua-backed.
- A controller is an optional app-level grouping of related operations (Go
  struct/package or Lua table/module), not a framework base class, router
  registry or component registry.
- Surfaces are projections of the operation catalog:
  - HTTP/OpenAPI: `hex/api` binds selected operations through Huma on the same
    `web.Server`/Echo instance; raw Echo routes remain an escape hatch.
  - Lua/REPL: operations can be inspected and invoked from the shared Lua
    environment/REPL; Lua scripts can also implement operations where schema
    requirements are satisfiable.
  - MCP: `hex/mcp` can expose operations as tools alongside custom tools; the
    operation catalog may make `huma/mcp` unnecessary rather than replacing
    `hex/mcp`. TASK-101 is re-evaluated against this model.
  - CLI/templates: operation invocation can be exposed later; template scripts
    and app operations share Lua/Go bridge machinery but remain distinct
    scopes.

### Proposed model (working sketch, not API commitment)

```
             Go controllers / Lua scripts
                         │
                 Operation catalog
             ┌───────────┼───────────┐
             ▼           ▼           ▼
        HTTP + Huma   Lua / REPL   MCP / CLI
        /OpenAPI
```

Go operations remain typed for Huma schema derivation. Lua can be a first-class
caller; whether Lua-defined operations become HTTP/OpenAPI operations is one of
the open questions below.

## Open questions

- **Package boundary:** does `hex/api` own the operation catalog plus the Huma
  HTTP projection, or should a transport-neutral operation package exist
  separately?
- **Lua operation implementations:** is the first cut Go-first operations with
  Lua as a first-class caller, or are `.lua`/`.tl`/`.fnl` operations first-class
  HTTP handlers too?
- **Lua schema source:** if Lua defines operations, how do they declare
  input/output/error schemas for validation/OpenAPI (reuse `hex/lua`
  module/record descriptors, a manifest, Teal types, or keep schema-less Lua
  operations out of OpenAPI until declared)?
- **Registration style:** explicit app/provider wiring (consistent with hex's
  current provider/container style) versus Algernon-style directory discovery;
  likely explicit by default with discovery opt-in.
- **Transport context:** how operations receive request-scoped data (principal,
  headers, trace, cancellation) without leaking HTTP into neutral handlers;
  how HTTP status/headers/streaming remain possible through the HTTP adapter or
  an escape hatch.
- **Errors:** how typed operation errors map to RFC 9457 `problem+json` over
  HTTP while remaining meaningful in Lua/REPL/MCP.
- **Controller/scaffold shape:** do `make controller` and the generated app stay
  raw Echo for low-level handlers and add a typed operation/controller pattern,
  or does the scaffold move toward operation groups?
- **MCP:** should `hex/mcp` expose the operation catalog as tools (and does that
  supersede TASK-101's Huma-MCP evaluation), while keeping custom/non-REST tools?
- **Spec artifact / API tab:** how TASK-100's `[api] spec` and static artifact
  relate to operation-catalog-generated specs; renderer choice and docs/wiki
  dogfood decision remain separate open items.

## Consequences

- TASK-99 is paused until this decision is accepted or superseded; TASK-100 and
  TASK-101 remain shaped by the outcome.
- Accepting this decision should produce an ADR and update TASK-99/100/101 (and
  possibly add design tasks for operation catalog, Lua operations, and MCP
  projection) before implementation resumes.
- Breaking scaffold/controller conventions is acceptable pre-1.0 if the model
  earns it; `hex/web` raw Echo routes remain available either way.
- `hex/mcp` remains the general MCP surface; no replacement by `huma/mcp` is
  assumed.
