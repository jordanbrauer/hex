# ADR 0036 — Canonical error model and boundary handling

- **Status:** Accepted
- **Packages:** `hex/errors`, `hex/errors/lua`, `hex/web`, `hex/model/http`, `hex/model/mcp`, `hex/lua`, `hex/bdd/lua`, `hex/repl/lua`, `hex/view/lua`, `hex/site/lua`, `hex/webtest/lua`
- **Design:** [`doc-15`](../../.backlog/docs/designs/error-model/doc-15%20-%20Error-model-and-boundary-handling.md)
- **Relates to:** decision-6 (trusted Lua), decision-16 (browser driver), decision-20 (actors, parked), decision-30 / ADR-0037 (authorization core; supersedes decision-24)

## Decision

Hex adopted one canonical error vocabulary, rendered by transport/process
boundaries:

- **`hex/errors` is the source of truth.** Errors carry a stable `Code`, a
  bounded `Kind`, a static message or named-attribute template, typed attributes
  attached with `slog`-style `With(...)`, structured validation `Fields`, safe
  `Details`, optional `Retryable`/`Visibility` metadata, and a local `Cause` chain.
  `err.Error()` is only a rendering; framework code never parses error text.
- **Simple path:** one-line immutable sentinels such as
  `var ErrOutOfStock = errors.Conflict("widget.out_of_stock", "insufficient stock for {sku}")`
  are real Go `*errors.Error` values implementing `error`. `.With(...)` and
  `.Wrap(cause)` return new instances without mutating the sentinel. Kind helpers
  (`Conflict`, `Invalid`, `Unauthorized`, `Forbidden`, `NotFound`,
  `RateLimited`, `Timeout`, `Unavailable`, `Internal`) provide default mapping.
  Plain `fmt.Errorf` and stdlib errors remain valid and normalize to `internal`.
- **No mandatory ceremony:** no global mutable registry, no required
  `AttrSpec`/schema/catalog, no exception hierarchy, no generated function per
  app error code. Optional advanced metadata (`Retryable`, `MessageKey`, `Doc`)
  and an optional `Catalog` are opt-in. Validation uses shared `FieldError`s.
- **Wire envelope:** adapters serialize only `code`, `kind`, rendered message,
  fields, public attributes/details, and retryability — never Go cause chains,
  stacks, headers, or internal-only details.
- **Transport mapping is adapter/provider-owned.** Kinds supply default HTTP
  status/title behavior; apps may configure custom code→status/title mapping in
  provider composition. `hex/web` gains a shared error/recovery boundary that
  renders RFC 9457 `application/problem+json` for all routes and recovered
  panics; `model/http` and `site/provider` reuse that normalization/reporting
  path (with HTML rendering as an override).
- **Lua speaks the same errors.** A descriptor-backed `require("errors")` module
  (static Go descriptor, generated `errors.d.tl` via `hex gen lua`/`just lua`,
  framework catalogue entry, LuaDoc/Teal drift gates) mirrors the kind helpers
  in snake_case. Lua error values are structured tables (`code/kind/message/
  fields/attrs`, `__tostring`, immutable `:with`/`:wrap`, `errors.is`,
  `errors.raise`). The `(value, err)` convention remains; moving `err` from
  string to table is a deliberate pre-1.0 ABI change. Static modules have
  hand-written descriptors; model/action modules remain programmatically built
  descriptors from the model catalog.
- **Boundaries own panic safety.** Domain code returns errors rather than
  hiding panics. Recover happens only at process/transport boundaries (HTTP,
  MCP, Lua protected calls/stored callbacks, BDD steps, queue/cron/job
  handlers, event subscribers, CLI/runner edges); recovered panics become
  canonical `internal` errors with generic public messages and local stack
  reporting. Lua `LState` remains serialized/owned per environment; `recover`
  cannot catch infinite loops/OOM/fatal runtime errors (trusted Lua per
  decision-6; untrusted sandboxing is separate). `Environment.Exec` must not
  re-panic at application boundaries; Lua errors convert to canonical errors.
- **One reporting seam.** A boundary reports an error once to `hex/log` and
  `hex/telemetry` with stable `error.code`/`error.kind`/fields/attrs and
  correlation metadata; metrics use bounded labels only. Localized user
  rendering may use `hex/i18n`, while logs/telemetry stay keyed by stable
  code/message metadata.
- **Events and actors stay separate.** Errors are synchronous control flow and
  are never delivered through `hex/events`. Events may carry structured failure
  notifications (`operation.failed`, security/audit/actor lifecycle) for
  observability; durable work uses `queue`/jobs. Event-bus hardening and the
  proposed actor runtime are separate workstreams that can consume the
  canonical `ErrorEnvelope` and reporter later.

## Context

Hex had typed `hex/errors` codes, model-specific `model.Error` context, and an
RFC 9457 writer in `model/http`, but error semantics were adapter-local
strings/formats in Lua modules, MCP, REPL, and BDD; `web` relied on Echo's
default recovery/handler; Lua module errors flattened to strings; and
`Environment.Exec` re-panicked escaped panics. Logging/telemetry had no stable
error field convention, and the event bus was minimal best-effort pub/sub. The
owner selected a cohesive error contract with minimal app ceremony and
structured metadata so logs, telemetry, HTTP, Lua, MCP, CLI, REPL, BDD, and
future actor/event integrations share one model.

## Consequences

- App/domain code defines errors once and returns them; HTTP/Lua/MCP/BDD/REPL
  renderings, logs, and telemetry all derive from the same structured metadata.
- Custom error codes/attrs work everywhere without transport imports or schema
  boilerplate; plain Go errors remain valid.
- Lua gains structured errors and consistent protected-call safety; existing
  string-error checks need migration to `err.message`/`tostring(err)`.
- HTTP gets one shared problem+json/panic boundary; `model/http` and site HTML
  handling become projections/overrides instead of separate error systems.
- Application error mapping/reporting is explicit provider composition, not
  hidden global state; errors cannot leak cause/stack/internal fields through
  public payloads.
- Events/actors are not coupled to error delivery; future actor/remote calls
  reuse the serializable envelope and reporter without redefining error types.
- Error definitions can later feed optional docs/REPL/OpenAPI introspection and
  i18n lookups without making a registry or schema mandatory.
