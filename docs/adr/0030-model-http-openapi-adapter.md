# ADR 0030 — Model HTTP/OpenAPI adapter on Echo v5 (no Huma)

- **Status:** Accepted
- **Packages:** `hex/model/http`, `hex/model/openapi`
- **Related:** ADR-0029, ADR-0006, doc-13
- **Supersedes:** decision-17 (Huma adoption removed)

## Decision

Hex adopted a package-only HTTP/OpenAPI projection over model actions on Echo
v5, implemented in `hex/model/http` with a dependency-free OpenAPI 3.1 builder
in `hex/model/openapi`. Huma was removed from the model/API direction: there is
no Huma dependency, no external operation/DTO framework, no Huma docs UI or
docs route, and no generated Go DTO/codegen component in the model path.

- **Construction and selection.** `modelhttp.New(catalog, Options)` builds
  immutable route plans and a cached OpenAPI 3.1 JSON document from the cached
  `ModelSchema`/`Action` metadata. Options cover an optional shared dispatcher,
  a route prefix, the spec path (default `/openapi.json`; `-` disables the
  route), OpenAPI title/version/description/servers, and optional model/action
  selection. Each model exposes its enabled schema actions by default;
  disabled model actions are absent, and `Options.Models`/`Options.Actions`
  filter the surface further. Unknown selections fail at construction.
- **Mounting and coexistence.** `Adapter.Mount(server, middleware...)` accepts
  any server with `Echo() *echo.Echo`; `*web.Server` satisfies it without
  importing `hex/web` into the adapter. It registers model action routes and
  the spec route on the same Echo instance and middleware stack. Middleware
  passed to `Mount` wraps the adapter routes (for example auth or request
  context injection). Raw Echo routes and middleware remain unaffected and
  coexist on the same server.
- **Action routes.** Default actions map to `GET /<collection>` (index),
  `GET /<collection>/:<primary>` (show), `POST /<collection>` (store, 201),
  `PATCH /<collection>/:<primary>` (update, 200), and
  `DELETE /<collection>/:<primary>` (destroy, 204). Custom actions map to
  `POST /<collection>/<action>`. The path parameter uses the primary field's
  `httpx` name (from `model:"primary"`).
- **Schema-driven binding and encoding.** Requests bind path parameters from
  primary metadata, index query parameters from `ListQuery` (`limit`,
  `offset`), and JSON bodies from visible writable model fields. Hidden
  (`httpx:"-"`), readonly, transient, and relation fields are not bound from
  bodies. Custom action inputs are reflected from their `httpx` tags: plain
  names bind JSON body fields, while `query:<name>`, `header:<name>`,
  `path:<name>`, and `body:<name>` select input locations. Responses encode
  model/custom output fields from `httpx` names and visibility, never from
  generic `json`/`yaml`/`toml` tags.
- **Dispatch and errors.** Every route calls the shared `model.Dispatcher`, so
  validation, policy, hooks, transactions, and typed model errors stay in
  model core. Successful responses use 200/201/204. Validation failures return
  `422 application/problem+json`; typed `hex/model`/`hex/errors` failures map
  to RFC 9457 problem responses (`400`, `401`, `403`, `404`, `409`, `422`,
  `500`) with `model`, `action`, and structured `fields` extension members.
- **Programmatic OpenAPI 3.1.** `model/openapi` builds the document from the
  same model/action metadata: paths, operations, parameters, request bodies,
  responses (including documented error responses per operation), and
  `components.schemas` refs for output models, writable input models, relation
  targets (cycle-safe), custom action inputs/outputs, and `Problem`/
  `FieldError`. Required, enum, format, readonly, transient, and relation
  visibility derive from `httpx`/`model`/`validate` tags.
- **Package-only surface.** The adapter ships without a provider or config
  file; applications wire it from their own provider against the container's
  `*model.Catalog` and `*web.Server`. Core `hex/model` stays transport-free
  and the repository architecture fitness check enforces that boundary.
- **Raw controllers.** `hex make controller` continued to scaffold raw Echo
  handlers. Controller guidance now positions raw controllers as the escape
  hatch for endpoints outside the model action projection and notes that they
  coexist with the model HTTP adapter on the same Echo server.

## Context

ADR-0029 and doc-13 made model actions the shared operation catalog and
defined surfaces as projections over the same dispatcher. Decision-17's Huma
wrapper predated the model layer and was already superseded; Huma would have
added an external schema/DTO framework and code-generation coupling that the
model-first direction rejects. Echo v5 already provides the shared server,
middleware stack, and router via `hex/web`, so a small adapter can register
model routes directly and generate OpenAPI 3.1 programmatically from cached
metadata. Keeping the adapter package-only preserved the earlier package-only
API direction and avoided provider ordering traps. Raw Echo controllers remain
necessary for low-level, streaming, or hand-shaped endpoints, and existing
routes must continue to work alongside model routes.

## Consequences

- No Huma module appears in `go.mod`/`go.sum`, and no Huma docs UI or docs
  route is registered. OpenAPI 3.1 is generated in-process with standard
  library JSON only.
- Model CRUD and custom actions get HTTP routes, validation, RFC 9457 errors,
  and OpenAPI documentation from one schema source without hand-written DTOs
  or generated Go files.
- Responses and request binding follow `httpx` surface names/visibility even
  when structs carry unrelated `json` tags; hidden fields stay hidden.
- Custom action inputs use `httpx` location prefixes to bind query/header/path
  fields; plain custom inputs bind from JSON bodies only.
- The adapter does not invent authentication or security schemes; apps wrap
  routes with Echo middleware via `Mount` or global middleware, and raw Echo
  routes remain the escape hatch.
- `hex/model` remains transport-free; future surfaces (Lua, CLI, MCP) continue
  to consume the same action dispatcher rather than the HTTP adapter.
