---
title: Model MCP projection
summary: "The package-only Model Context Protocol projection over model actions: registers selected actions as tools on an existing hex/mcp server, derives schemas from model/httpx/validate metadata, and dispatches directly with no HTTP bridge or Huma dependency."
aliases: [model mcp, hex/model/mcp, model mcp adapter, model action tools, model tools]
tags: [reference, model, mcp]
verified_until: 2027-06-08
infobox:
  package: "`hex/model/mcp`"
  related: "[[Model]], [[MCP]], [[Model HTTP and OpenAPI]], [[Model Lua projection]], [[Model CLI projection]]"
---

# Model MCP projection

`hex/model/mcp` (package `modelmcp`) registers selected model actions from the
cached model/action catalog as tools on an existing `hex/mcp` server. Tool calls
bind arguments into the action's typed input and invoke the shared
`model.Dispatcher` directly — there is no internal HTTP round trip, no Huma
dependency, no `huma/mcp` bridge, and no new external MCP bridge dependency; it
uses the existing `mark3labs/mcp-go` dependency only (ADR-0031,
`docs/adr/0031-model-mcp-adapter.md`).

The adapter is package-only and intentionally does not import `hex/mcp`:
`Adapter.Mount` accepts any value with `MCP() *server.MCPServer`, which
`*mcp.Server` satisfies. Applications construct and mount the adapter from their
own provider after the model and MCP providers have registered, for example
during Boot. Existing custom and site tools/resources on the same server remain
untouched.

## When to use it

- You want model actions callable by MCP clients (editor agents, chat
  assistants, automation) beside an app's custom and site tools.
- You want tool input schemas and descriptions derived from the same model tags,
  validation rules, and action selection as HTTP, Lua, and CLI.
- You want model errors to arrive as recoverable MCP tool errors rather than
  transport failures.

Do not use it to expose arbitrary non-model Go functions — use `hex/mcp`
directly for custom tools. Do not expect an auth layer from the adapter itself:
MCP transport and tool access follow the app's MCP server configuration; wrap
or gate the endpoint as needed. Tool calls dispatch with the MCP request
`context.Context`, so auth middleware that binds a Principal and Authorizer
reaches `modelauthz.Policy`; without a Principal the policy sees anonymous and
denies (401). Restrict exposed actions with `Options.Actions` when resource
actions are not backed by a resource-loading controller. See
[[Model authorization]].

## Construction and mounting

```go
catalog, err := container.Make[*model.Catalog](app, "models")
if err != nil {
	return fmt.Errorf("model mcp: resolve catalog: %w", err)
}

dispatcher, err := container.Make[*model.Dispatcher](app, DispatcherBinding)
if err != nil {
	return fmt.Errorf("model mcp: resolve dispatcher: %w", err)
}

adapter, err := modelmcp.New(catalog, modelmcp.Options{
	Dispatcher: dispatcher,
	Models:     []string{"Widget"},
	Actions: map[string][]string{
		"Widget": {"index", "show", "store"},
	},
	ToolNames: map[string]map[string]string{
		"Widget": {"store": "widget_create"},
	},
})
if err != nil {
	return err
}

mcpServer, err := container.Make[*mcp.Server](app, "mcp")
if err != nil {
	return fmt.Errorf("model mcp: resolve mcp server: %w", err)
}

return adapter.Mount(mcpServer)
```

| Option | Default | Meaning |
|---|---|---|
| `Dispatcher` | default over the catalog | Shared `*model.Dispatcher` to call. |
| `Models` | every registered model | Restrict which model names are exposed. |
| `Actions` | every enabled action | Map of model name to whitelisted action names. |
| `ToolNames` | `<model>_<action>` | Per-model/action tool-name override map. |
| `ErrorReporter` | `log.ReportError` | Receives one canonical report for every failed tool call (`mcp.tool`). Nil uses the default `hex/log` + `hex/telemetry` reporter; a custom reporter replaces it, so delegate once to keep default reporting. |

Each exposed model action defaults to the snake_case tool name
`<model>_<action>` — for example `widget_store`, `widget_index`,
`widget_publish`. Disabled and unselected actions are absent. Unknown, disabled,
unselected, duplicate, or invalid selections and tool-name overrides fail at
construction. `New` is immutable and safe for concurrent tool calls once
mounted.

`Adapter.Mount(server)` checks every tool name before registering any, refusing
to replace an existing tool so custom and site tools stay untouched. It
registers through the `mcp-go` escape hatch atomically after all name checks
pass.

## Tool contracts

Tool descriptions derive from action metadata (`Action.Description` or the
default CRUD summary). Input schemas are generated from cached model/action
metadata plus `httpx` and `validate` tags:

| Action | Input schema | Annotations |
|---|---|---|
| `index` | Optional `limit`/`offset` integers, `filters` object keyed by allowlisted `query` fields, and `sorts`/`include` string arrays; declares the `Page` output schema (`items`/`total`/`limit`/`offset`). | Read-only, non-destructive, idempotent. |
| `show` | Required primary field under its `httpx` name plus optional `include` string array. | Read-only, non-destructive, idempotent. |
| `store` | Writable visible model fields, with required/enum/format/bounds from `validate` rules. | Non-read-only; not destructive/idempotent by default. |
| `update` | Primary field (required) plus writable visible model fields. | Non-read-only; not destructive/idempotent by default. |
| `destroy` | Required primary field under its `httpx` name. | Non-read-only, destructive, idempotent. |
| custom action | All visible `httpx` fields flattened into one JSON object (location prefixes stripped); non-struct input becomes a single `value` property. | Non-read-only; not destructive/idempotent by default. |

Hidden (`httpx:"-"`), readonly, transient, and relation fields never appear in
writable schemas. Filter keys and sort names must be allowlisted by a `query`
struct tag, sort names accept a leading `-` for descending, and includes must
be declared relation names or dotted relation paths; invalid query arguments
return invalid-argument tool errors. Required, enum, format, length, and numeric
bounds derive from validation rules. Index results use the `Page` object
(`items`/`total`/`limit`/`offset`) and declare it as the tool output schema;
show returns the model record. Successful results are JSON-encoded from `httpx` field names
and visibility, never generic `json`/`yaml`/`toml` tags; hidden and
relation-projected fields follow the same model surface rules as HTTP.

> [!NOTE]
> Tool input schemas are derived from the model tag contract (`httpx` and
> `validate`), not from Go struct `json` tags. If you are also exposing custom
> tools through `hex/mcp` directly, those use their own `json`/`jsonschema` tags
> as documented in [[MCP]].

## Dispatch and errors

Tool handlers bind JSON arguments into the action's typed input and call
`model.Dispatcher.Invoke`, so validation, policy, hooks, transactions, and typed
model errors stay in model core. Tool failures are returned as structured MCP
tool errors (`IsError: true`), not transport failures: `structuredContent`
carries the wire-safe canonical `ErrorEnvelope` plus optional model/action
context, and the text content is the equivalent JSON fallback. Raw Go error
strings are never the primary contract:

```json
{
  "code": "invalid_argument",
  "kind": "invalid_argument",
  "message": "model Widget action store: validation failed: name: is required; status: string must be one of [draft published]",
  "fields": [
    { "field": "name", "path": ["name"], "code": "required", "message": "is required" }
  ],
  "attrs": { "sku": "A-1" },
  "details": { "hint": "retry later" },
  "retryable": false,
  "model": "Widget",
  "action": "store"
}
```

`code`, `kind`, rendered `message`, `fields`, public `attrs`/`details`, and
`retryable` come from `hex/errors.EnvelopeOf`; `model`/`action` come from the
dispatcher's `*model.Error` (or the tool plan for bind failures). Argument bind
failures normalize to `code=kind=invalid_argument` with an
`invalid arguments: ...` message. Plain Go errors normalize to the generic
internal envelope, and a panicking action handler is recovered into a generic
internal tool error without leaking its cause or Go stack. Local errors keep
their full message/cause on the server side.

Each failed tool call is reported exactly once through
`Options.ErrorReporter` (default `log.ReportError`) with operation `mcp.tool`,
model/action context, request/trace/principal correlation where available, and
local `mcp.tool` log context. The local log keeps the cause and panic stack;
the structured tool result never includes them. A custom reporter replaces the
default, so call `log.ReportError` once from it if you want to keep canonical
reporting.

`hex/mcp` reports the tool error to the client; the model can see it and
recover. Successful results are JSON-encoded using `httpx` names and
visibility — for example a stored widget includes `id`, `name`, `price_cents`,
`status`, `created_at`, `updated_at` and omits a hidden `secret`.

## Coexistence with the MCP server

`modelmcp` registers tools on the app's existing `*mcp.Server`; the
`hex/mcp/provider` still owns the streamable-HTTP endpoint (`/mcp` by default),
server config, and lifecycle. Site tools registered by `hex/site/provider` and
any custom tools or static resources remain on the same server. Register tools
before the server starts serving (during provider Boot); a colliding tool name
fails mounting before any tool is added.

## Failure modes

| Situation | Result |
|---|---|
| Nil catalog | `modelmcp: nil catalog` at construction. |
| Unknown/disabled model or action selection | Construction error naming the model/action. |
| Duplicate or invalid tool name | Construction error naming the model/action or name. |
| Tool name already registered on the server | Mount error; no model tools are added. |
| Nil server or server without `MCP()` | Mount error. |
| Arguments fail to bind | Structured `invalid_argument` MCP tool error (`invalid arguments: ...`, model/action context). |
| Validation / policy / handler / rollback error | Structured MCP tool error with canonical envelope, model/action and field context; transaction rolled back. |
| Authz denial / unauthenticated caller | Structured `forbidden` (403) or `unauthorized` (401) tool error with safe `action`/`resource_type`/`resource_id` attrs, no policy internals. |
| Plain Go error or action panic | Generic internal structured tool error; cause/stack stays local and is not serialized. |
| Hidden field in arguments or result | Ignored on input; omitted from output. |
| Missing catalog/dispatcher binding in app wiring | The application provider's resolve error (`container: binding "…" not found`). |

## References

- GoDoc: [`hex/model/mcp`](https://pkg.go.dev/github.com/jordanbrauer/hex/model/mcp)
- ADR-0029 (`docs/adr/0029-model-and-operation-architecture.md`),
  ADR-0031 (`docs/adr/0031-model-mcp-adapter.md`), ADR-0021
  (`docs/adr/0021-hex-mcp.md`)
- Tests: `model/mcp/registration_test.go`, `model/mcp/invocation_test.go`,
  `model/mcp/errors_test.go`, `model/mcp/reporting_test.go`, `model/mcp/lifecycle_test.go`,
  `model/mcp/architecture_test.go`, `model/conformance_test.go`,
  `examples/parity/mcp_test.go`
- Related: [[Model]], [[Model authorization]], [[MCP]], [[Model HTTP and OpenAPI]],
  [[Model Lua projection]], [[Model CLI projection]]
