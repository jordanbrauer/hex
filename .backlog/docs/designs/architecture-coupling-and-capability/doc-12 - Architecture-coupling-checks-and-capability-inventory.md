---
id: doc-12
title: Architecture coupling checks and capability inventory
type: specification
created_date: '2026-12-16T19:13:00Z'
---
# Architecture coupling checks and capability inventory

**Status:** agreed direction — baseline architecture check implemented in
`architecture_test.go`; resource/model design follows separately in doc-13.

**Date:** 2026-12-16

**Scope:** how to measure coupling in `hex` and a current inventory of where the
framework has strong opinions, partial opinions, and missing opinions. The
resource/operation design discussion follows separately; this document records
the constraints for that discussion without pre-deciding it.

---

## 1. Purpose

Hex has a deliberate composition model: service providers own construction,
configuration, lifecycle, and optional Lua bindings; apps assemble providers
explicitly; generated application code is first-class source the user owns.

That model is easy to preserve in prose and easy to erode in code. We want
measurable architecture checks and an inventory of capability gaps so that
future opinions (especially a resource/operation model) strengthen the
provider/plugin model rather than bypassing it.

Two owner constraints are fixed before this work:

1. **Migrations are raw SQL, intentionally.** Migration files remain standalone
   SQL artifacts; executing them must never depend on importing application
   code, models, runtime state, or generated descriptors. Generators may emit
   raw SQL files, but migrations are not derived at runtime.
2. **Generators are code-over-configuration, intentionally.** The scaffolder
   follows the Laravel/Rails/Phoenix convention: generated Go/Pug/Lua/SQL/TOML
   is readable, editable application source, not a thin wrapper over an
   obligatory runtime descriptor. A future model/resource feature must work
   with code-first generators; generated code may choose to use framework
   descriptors, but descriptor-only codegen is not the default.

## 2. Decoupling metrics

### 2.1 Static package graph

Measure the production import graph per package (not aggregated by top-level
directory, which hides provider/transport edges):

- **Ce (efferent coupling):** internal `hex/*` packages imported by a package.
- **Ca (afferent coupling):** internal packages importing it.
- **Instability:** `Ce / (Ca + Ce)`.
- **Layer violations:** imports that point from a core service to a transport,
  UI, adapter, provider, generator, or command package.
- **Transitive reach:** how many optional feature packages become reachable from
  a core package.
- **Surface size:** exported symbols per package (a secondary maintainability
  signal, not a hard gate).

Go already prevents import cycles, so the useful check is direction and blast
radius, not cycle detection.

### 2.2 Proposed package roles

A checked role manifest should classify every package by responsibility, with
explicit exceptions rather than path-based guesswork:

- **Kernel/foundation:** `container`, `provider`, `config`, `env`, `log`,
  `events`, `errors`, `build`, `clock`, `id`, `hash`, `retry`, and similar
  dependency-free building blocks.
- **Core services:** feature packages such as `db`, `cache`, `disk`, `queue`,
  `pool`, `cron`, `policy`, `i18n`, `search`, `ai`, `telemetry`, `ratelimit`,
  `featureflag`, `validate`, `asset`, `web`, `view`, `content`, `lua`, `mcp`,
  `cli`, `tui`.
- **Profiles/adapters:** `site`, `site/*`, `view/*`, `web/*`, and other
  composed profile packages.
- **Provider/plugin glue:** `*/provider`, `*/lua`, `*/lua/provider`, and
  theme/script adapters. These packages are allowed to depend on core services
  and transports to wire them together.
- **Composition/tooling:** `cmd/hex`, `gen`, examples, generated app glue, and
  test harnesses (`hextest`, `webtest`). These may fan out intentionally.

Rules to encode as fitness functions:

- Core service packages must not import `web`, `mcp`, `cli`, `tui`, `gen`,
  `cmd`, or `provider` implementation packages. Transport composition belongs
  in providers/profiles or the application.
- Core services may import kernel/foundation and narrowly-scoped shared
  contracts; they must not import generated app code or `cmd/hex`.
- Provider/adapter packages may import core services and transports; they must
  not be imported back by core services.
- `view` core stays free of internal feature imports; `content` delegates to
  `view`; `web` stays a server/middleware wrapper and must not absorb API,
  model, or view concerns.
- New exceptions are recorded with a reason and removed when the composition
  seam can be used instead.

### 2.3 Runtime/composition coupling

Static imports do not measure the hex-specific coupling that matters:

- Container binding keys and lookup sites (string-key coupling).
- Package-level global defaults/state (`config.SetDefault`, log globals, shared
  Lua environments).
- Provider ordering dependencies (`web` before `view`, config before
  consumers, etc.).
- Number of distinct extension/registration mechanisms:
  - providers and container bindings;
  - embedded `Configs()`/publishing;
  - Lua module descriptors and Teal stubs;
  - view template scripts/scopes;
  - site hooks/blocks;
  - project `.hex/command` Lua app command plugins (plus temporary user-root CLI command plugins, TASK-277);
  - Cobra commands;
  - MCP tools/resources;
  - theme/assets.
- Replaceability: can a service be swapped in a test or app via provider
  wiring/binding without editing core or transport packages?
- Blast radius: how many packages/files are required to add one vertical
  capability across surfaces.

These should be measured by small AST/grep scripts and by contract tests, not
estimated.

### 2.4 Capability/surface matrix

Maintain a matrix per capability (config, migrations, validation, policy,
assets, Lua, HTTP, CLI, REPL, MCP, TUI, view, codegen, tests) recording:

- strong opinion / partial / missing / intentionally userland;
- provider lifecycle support;
- config publishing support;
- Lua binding/stub coverage;
- transport projections;
- test/gate coverage.

The matrix is a design dashboard; CI gates enforce the architecture rules and
the non-regression parts of the matrix, not an arbitrary score.

### 2.5 Baseline snapshot (current working state)

A quick scan at the 2026-12-16 baseline (130 packages) shows the core isolation
is already good:

- `view` core imports **zero** internal packages.
- `content` imports only `view`.
- `web` imports only `log`.
- `mcp` imports only `build` and `log`.
- Most service wrappers have `provider` packages; utility packages generally do
  not need one by design.
- Coupling concentrates in the intended composition layers: `*/provider` glue,
  `site`, `gen`, and `cmd/hex`.
- High fan-in hubs are `container`, `provider`, `lua`, `log`, and `config`;
  high fan-out composition packages are `gen`, `cmd/hex`, and `site`.

This baseline is directional evidence, not a mandate to preserve aggregate
numbers. The per-package role manifest and fitness gates are the durable
artifacts.

### 2.6 Implemented baseline check

The first baseline fitness gate lives in `architecture_test.go` at the repo
root and runs automatically under `go test ./...`; `just arch` runs it verbosely
to print the current fan-in/fan-out metrics. It enforces the direction rules
against the internal import graph (`go list -json ./...`):

- core packages must not import transport/UI/tooling packages (`web`, `mcp`,
  `cli`, `tui`, `gen`, `cmd`) or provider glue (`*/provider`/`provider`);
- non-Lua packages must not import the Lua runtime/bindings;
- `view` core has no internal imports; `content` only imports `view`;
- provider glue, `site` profiles, generators, `cmd`, examples, and test harnesses
  are exempt from the core-direction rule;
- one explicit exception is recorded with a reason:
  `lua/repl -> tui/components/repl` (REPL presentation uses the TUI component).

The check reports the coupling baseline but does not enforce aggregate numeric
thresholds yet; thresholds should be derived from benchmarks/architecture
review, not hard-coded prematurely.

## 3. Capability inventory

*2026-12-21 grooming note: this inventory was refreshed against the shipped
auth/session/crypt, model, REPL, error-model, and browser/Lua acceptance
work — see the updated rows below.*

Status legend: **strong** = an explicit framework convention exists;
**partial** = mechanism exists but conventions are missing/inconsistent;
**missing** = no shared opinion yet; **userland** = intentionally left to the
application for now.

| Capability | Existing opinion | Status / missing opinion |
|---|---|---|
| App assembly / lifecycle | Provider Register→Boot→Shutdown, container bindings, explicit provider order | Strong. Missing: provider dependency/capability declarations beyond documentation and explicit order; health/resource lifecycle ownership (decision-15 parked). |
| Configuration | Embedded TOML+CUE via `Configs()`, layered store, env map, `hex publish` | Strong. Keep provider-owned config; avoid implicit global reads in new core opinions. |
| Assets / frontend | `asset` source/prefix/manifest contract, Vite/pnpm scaffolding, `asset()` in views | Strong. Remaining: manifest logical keys/hashing and component asset conventions are future work. |
| Lua runtime / REPL | Shared environment, module/function/record descriptors, `(value, err)`, generated Teal stubs/LuaDoc, REPL/run commands, template scripts | Strong for framework modules. Missing: app resource/operation exposure, broader package binding coverage, app capability inspection in REPL/LSP. |
| Views / components | Pug/Go templates, directory Lua scopes, mixins, HTMX/Alpine-friendly rendering, view bundles | Strong engine mechanics; component composition/data contract intentionally userland. Mixins inline; routable components are templates (or userland wrappers). |
| CLI / codegen | Cobra command tree, `hex init`, `hex make` generators (Laravel/Rails/Phoenix style), Lua command plugins | Strong scaffolding. Missing: resource/operation-aware generators, CLI projection from shared capabilities. Custom generators are CLI-only under `.hex/generator/` (m-26 TASK-273–276; TASK-13 superseded). |
| HTTP / API | Echo v5 `web` wrapper, middleware stack, raw controller generator, `model/http` with programmatic OpenAPI 3.1, `errors` HTTP boundary | Strong. `model/http` + `/openapi.json` shipped (ADR-0029/0030/0036); raw Echo remains escape hatch. |
| MCP | Thin `mcp-go` wrapper (`hex/mcp`), provider mounting `/mcp`, custom tools/resources, `model/mcp` action adapter | Strong. Model-action catalog → `hex/mcp` tool adapter shipped (ADR-0031); custom tools coexist. |
| TUI | Bubble Tea component library (`spinner`, `progress`, REPL UI pieces) | Partial/userland. No provider shell, capability projection, or app-level state convention. |
| Domain / data model | `db` driver abstraction, raw SQL migrations, `make domain` entity/repository/service/errors stubs, `model` runtime + projections (ADR-0029–0033) | Strong model runtime (schema, catalog, dispatcher, hooks, transactions, policy seam); migrations stay raw SQL; `model/http|openapi|lua|cli|mcp` shipped. |
| Validation / errors | `validate` package, `errors` typed model + `errors/lua` + `web` error boundary (ADR-0036), Lua tuples, Echo errors | Strong. Canonical error contract and transport mapping shipped (TASK-218–223). |
| AuthN / AuthZ | `auth` (Principal/context, guards/providers, abilities, Authorizer, session/basic guards, `auth/http` middleware + login throttle), `session`, `crypt`, optional `auth/rbac` over `policy/sql` (ADR-0037/decision-30) | Strong. Principal, resource policy enforcement, and operation authorization shipped; deferred capabilities tracked as TASK-242–247. |
| Events / queue / cron | Event bus, provider-backed queue/pool/cron; Lua event bindings | Partial. No resource/model lifecycle hooks or operation-to-job contracts; wrappers exist independently. |
| Observability | Structured log, telemetry provider, log→OTel correlation bridge, build info | Strong utilities. Missing: automatic operation/resource correlation conventions (traces/logs/errors by capability). |
| Testing | `hextest`, `webtest`, `bdd`, `webtest/browser` (chromedp, ADR-0035), `bdd/lua` + `webtest/lua`, examples; `just examples` gate | Strong. Browser and Lua-authored acceptance tiers shipped (decisions 16, 26 accepted; TASK-97, 212–216 Done); hurl E2E parked (decision-25). |
| Plugins / hackability | Providers + config/assets publishing + Lua descriptors + CLI plugins + hooks/scripts | Strong mechanism set; missing a unified capability/plugin manifest tying resources/operations to config, Lua, CLI, MCP, assets, and tests. |

## 4. Directional principles for the next design

These follow from the inventory and the existing provider/plugin architecture:

1. **Providers stay the installation/lifecycle seam.** New capabilities should
   arrive through providers (or adapter packages wired by providers), with
   embedded defaults, `Configs()` where config is needed, and clean shutdown.
2. **Code-first generators stay code-first.** Resource/operation scaffolding
   should generate readable application code and raw SQL migrations when asked;
   it should not force an opaque runtime manifest.
3. **Migrations stay plain SQL.** No runtime model introspection, application
   code import, or generated state is required to execute migrations.
4. **Surface projections share contracts, not implementation.** HTTP, Lua/REPL,
   CLI, MCP, TUI, and views should project the same capability/operation
   semantics where it makes sense, while keeping transport-specific code in
   adapters.
5. **Add opinions where ambiguity hurts composition.** The largest missing
   opinion is the resource/domain model; operations follow from it. The
   resource-first instinct is noted for the next discussion, but no resource
   API is fixed by this document.
6. **Measure before claiming decoupling.** Add the package role manifest,
   import-direction gates, runtime-coupling inventory, and capability matrix
   before introducing a large cross-surface model.

## 5. Out of scope / next discussion

- Resource/operation API design (resource fields, actions, persistence,
  validation, policy, lifecycle hooks, code generation, Lua/HTTP/CLI/MCP/TUI
  projections).
- Whether a separate `hex/api` package is needed for the Echo/OpenAPI adapter or whether it lives under `hex/model` adapters.
- Concrete architecture-check implementation details (whether `just arch`, a
  Go test, `depguard`, or a small `go/packages` tool) — this doc defines what
  to measure first.
- Rewriting existing packages to remove intentional exceptions; the role
  manifest records exceptions explicitly.
