# ADR 0031 — Model MCP adapter over hex/mcp

- **Status:** Accepted
- **Packages:** `hex/model/mcp`
- **Related:** ADR-0029, ADR-0021, doc-13

## Decision

Hex adopted a package-only Model Context Protocol projection over model
actions in `hex/model/mcp` (package `modelmcp`). It registers selected model
actions from the cached model/action catalog as tools on an existing `hex/mcp`
server and invokes the shared `model.Dispatcher` directly. There is no internal
HTTP round trip, no Huma or `huma/mcp` bridge, and no new external MCP bridge
dependency; the adapter uses the existing `mark3labs/mcp-go` wrapper only.

- **Construction and selection.** `modelmcp.New(catalog, Options)` builds
  immutable tool plans from cached `ModelSchema`/`Action` metadata. Options
  cover an optional shared dispatcher, model/action selection (`Models`,
  `Actions`), and per-model/action tool-name overrides (`ToolNames`). Each
  exposed model action defaults to the snake_case tool name
  `<model>_<action>` (for example `widget_store`). Disabled and unselected
  actions are absent; unknown, disabled, unselected, duplicate, or invalid
  selections and tool-name overrides fail at construction.
- **Mounting and coexistence.** `Adapter.Mount(server)` accepts any value with
  `MCP() *server.MCPServer`, which `*mcp.Server` satisfies without importing
  `hex/mcp` into the adapter. It registers tools through the mcp-go escape
  hatch and refuses to replace an existing tool name, so custom and site tools
  and resources on the same server remain untouched. Registration is atomic
  after all name checks pass.
- **Metadata-derived tool contracts.** Tool descriptions derive from action
  metadata (`Action.Description` or the default CRUD operation summary). Input
  schemas are generated from cached model/action metadata plus the settled
  `httpx` and `validate` tags: `index` exposes `limit`/`offset`, `show` and
  `destroy` expose the primary field under its `httpx` name, `store` and
  `update` expose writable visible model fields (with the primary ID included
  for `update`), and custom action struct inputs flatten all visible `httpx`
  fields into one JSON object with location prefixes stripped. Hidden
  (`httpx:"-"`), readonly, transient, and relation fields stay out of writable
  schemas; `require`, enum, format, length, and numeric bounds derive from
  validation rules. Non-struct custom inputs use a single `value` property.
  Read-only actions carry read-only annotations; destructive actions carry
  destructive annotations.
- **Dispatch and errors.** Tool handlers bind JSON arguments into the action's
  typed input and call `model.Dispatcher.Invoke`, so validation, policy,
  hooks, transactions, and typed model errors stay in model core. Bind
  failures, validation failures, and typed `hex/model`/`hex/errors` failures
  are returned as MCP tool errors (`IsError`), not transport failures, with
  model/action context and field messages preserved. Successful results are
  JSON-encoded using `httpx` field names and visibility, never generic
  `json`/`yaml`/`toml` tags; hidden and relation-projected fields follow the
  same model surface rules as HTTP.
- **Package-only surface.** The adapter ships without a provider or config
  file. Applications resolve the `*model.Catalog` and `*mcp.Server` from the
  container in their own provider's Boot (after `model/provider` and
  `mcp/provider` have registered), construct the adapter with
  `modelmcp.New`, and call `Mount`. This avoids Register-time
  `container.Make` ordering traps and keeps `hex/model` transport-free.

## Context

ADR-0029 and doc-13 made model actions the shared operation catalog and
defined surfaces as projections over the same dispatcher. The earlier m-7
ticket considered a Huma-backed MCP bridge, but Huma was removed from the
model direction and an internal HTTP bridge would duplicate request binding,
validation, and error mapping while coupling MCP availability to HTTP. The
existing `hex/mcp` server already owns the streamable-HTTP transport and
supports custom tools/resources through `mcp-go`. Registering model actions
directly on that server preserves coexistence with site and custom tools,
keeps transport-free model core intact, and lets the adapter derive contracts
from the same cached schema and tags as the other surfaces.

## Consequences

- Model CRUD and custom actions become MCP tools alongside custom and site
  tools without a second server, HTTP round trip, or bridge dependency.
- Model/MCP tool schemas, descriptions, visibility, and results stay consistent
  with the model tag contract and the HTTP surface; hidden fields stay hidden
  and generic serialization tags are not consulted.
- Validation, policy, hooks, and transactions run exactly once through the
  shared dispatcher; model errors surface as recoverable MCP tool errors with
  model/action context.
- `hex/model` stays transport-free and the repository architecture fitness
  check enforces that boundary; `hex/model/mcp` imports no `hex/mcp`, `hex/web`,
  `hex/model/http`, `net/http`, or provider glue.
- Applications own adapter wiring in a provider Boot step; no new provider or
  config namespace is required for the initial projection.
