# ADR 0025 — hex/ai wraps charm.land/fantasy

- **Status:** Accepted
- **Packages:** `hex/ai` (aliases, default agent, tools, registry, conversation store), `hex/ai/anthropic` + `hex/ai/openai` (provider factories), `hex/ai/provider` (service provider + embedded config), `hex/ai/lua` + `hex/ai/lua/provider` (the Lua `ai` module)
- **Related:** ADR-0002 (single module), ADR-0007 (`hex/lua` runtime), ADR-0021 (`hex/mcp` names `hex/ai` as related)
- **Tracker:** milestone m-0, TASK-82 (TASK-91 wired `ai.settings` into the provider; TASK-95 tracks persistent `ConversationStore` drivers)

## Decision

We added a top-level `hex/ai` package that wraps
[`charm.land/fantasy`](https://pkg.go.dev/charm.land/fantasy), pinned at
`v0.35.2`, and gave it the shape the rest of the framework already uses:
a thin hex-owned surface, per-driver subpackages, a service provider,
embedded config, and an escape hatch to the underlying library.

### What hex owns, what fantasy owns

`hex/ai` owns the hex-shaped concerns:

- One import path (`hex/ai`) whose core package imports nothing but
  fantasy and the standard library — no vendor SDK types appear in a
  consumer's code.
- A process-wide **default agent** (`SetDefault` / `Default`) plus the
  package-level convenience calls `Generate`, `Prompt`, and `Stream`,
  which return `ErrNoDefaultAgent` when no default is installed.
- Type **aliases** (Go's `=` form, identity not a distinct type) for the
  core fantasy types: `Agent`, `Provider`, `LanguageModel`, `Tool`,
  `Call`, `StreamCall`, `Result`, `StepResult`, `Message`, `MessagePart`,
  `Usage`, `ToolChoice`, `AgentOption`, `ToolCall`, `ToolResponse`,
  `ToolInfo`. Two option helpers are re-exported verbatim
  (`WithSystemPrompt`, `WithTools`) and `NewAgent` wraps
  `fantasy.NewAgent` verbatim, so ordinary agents stay inside the hex
  namespace.
- Typed tool construction: `NewTool[Input]` and `NewParallelTool[Input]`
  over `fantasy.NewAgentTool` / `fantasy.NewParallelAgentTool`. The input
  struct produces the JSON schema by reflection.
- A `ToolRegistry` (lookup by name, stable `Names` ordering) with an
  in-memory implementation, so modules that dispatch by string identifier
  — the Lua bindings today — resolve tools from the container instead of
  importing the agent.
- A `ConversationStore` (Load / Save / Delete, keyed by an opaque
  caller-chosen ID) with an in-memory implementation. Multi-turn history
  is caller-managed: nothing in the framework trims, summarises, or
  durably persists it for you. Persistent drivers are tracked as
  TASK-95.
- Provider factories, config, and Lua bindings (below).

fantasy owns everything protocol-shaped: the agent loop, multi-step tool
execution, message and content JSON, streaming parts, retries, usage
accounting, and the per-vendor provider clients (`charmbracelet/openai-go`,
`charmbracelet/anthropic-sdk-go`) with their `LanguageModel`
implementations.

### Why fantasy instead of hand-rolled clients or another SDK

`hex/ai` follows the wrapper rule in `AGENTS.md`: wrap a well-known
library rather than reinvent it. An LLM client is not one HTTP call — it
is an agent loop over multi-turn tool calls, a streaming protocol, a
retry policy, per-vendor message formats, and a model landscape that
changes frequently. Hand-rolling that in hex would have meant owning all
of it, in a package with no domain value, and tracking each vendor's API
changes ourselves.

We rejected two alternatives:

- **Calling vendor SDKs directly from `hex/ai`.** That leaks
  provider-specific types into app code and makes switching models a
  refactor rather than a config change. The per-provider subpackages
  exist precisely so `hex/ai` itself stays vendor-neutral.
- **A bespoke hex abstraction over vendor HTTP APIs.** fantasy already is
  that abstraction, in the same Charm ecosystem as `hex/log` and
  `hex/tui`, and it ships the multi-provider agent runtime hex would
  otherwise have to build and maintain.

### Driver shape: `hex/ai/anthropic`, `hex/ai/openai`

Each driver exports a name and a factory, mirroring `hex/db`'s
per-driver subpackage layout:

```go
package openai // and package anthropic

const Name = "openai" // the key registered in ai.provider.Factories

func Factory(ctx context.Context, store *config.Store) (fantasy.Provider, error)
```

The factory reads `ai.<name>.api_key` and falls back to the conventional
environment variable (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`) when the
config key is empty, then applies optional overrides: `base_url` for both
drivers, plus `organization` and `project` for OpenAI. A missing key is
an error, so misconfiguration fails during bootstrap (the provider
`Register` hooks) instead of on the first prompt.

The split matters for compile weight: `ai/openai` imports
`fantasy/providers/openai` and nothing from `ai/anthropic`, so a consumer
that registers only OpenAI never compiles the Anthropic SDK tree, and
vice versa. The core `hex/ai` package stays free of both.

### Provider wiring: `hex/ai/provider`

`hex/ai/provider.Provider` is the service provider. The consumer supplies
the provider selection in their own `app/provider/ai.go`:

```go
&aiprovider.Provider{
    Factories: map[string]aiprovider.Factory{
        openai.Name:    openai.Factory,
        anthropic.Name: anthropic.Factory,
    },
}
```

`Register` reads `ai.provider`, `ai.model`, `ai.system_prompt`, and the
`ai.settings` block from `hex/config`, dispatches to the matching
factory, resolves the `LanguageModel`, builds the tool registry (the
supplied `Registry` or a memory registry over `Tools`), and constructs
the agent with the system prompt, the full registry contents, the
config-derived settings options, and any `AgentOptions` passed through
verbatim. Config-derived options are applied first and `AgentOptions`
last, so a consumer option for the same setting wins; per-call `Call`
fields win over both. An optional `Configure(ai.Agent) error` hook runs
after construction. The provider then installs the agent as `hex/ai`'s
default and binds three container keys: `ai` (the agent), `ai.provider`
(the `fantasy.Provider`, for consumers that need more models from the
same vendor), and `ai.tools` (the `ToolRegistry`). `Shutdown` clears the
package default if it is still this provider's agent.

Config defaults and the CUE schema ship in the provider via `Configs()`
(`ai.toml` + `ai.cue`), so a consumer adds `aiprovider.Configs()` to
`hex/config.Provider.Sources` and overrides `provider`/`model` in their
own `config/ai.toml`. `hex init --ai openai|anthropic` scaffolds exactly
that: the provider factory file, the config file, and the config source
entry.

The tool registry is deliberately orthogonal to what an agent has
attached. The built agent carries every registered tool; a single call
narrows to a subset with fantasy's `Call.ActiveTools`.

### Lua surface: `hex/ai/lua` + `hex/ai/lua/provider`

`hex/ai/lua` exposes the default agent to Lua as the module `ai`, installed
by `hex/ai/lua/provider` through the module descriptor ADR-0026 defines
(`module.Install(env)` on the shared `hex/lua.Environment`):

> TASK-125 renamed the module from `agent` to `ai` and moved the binding onto
> the ADR-0026 descriptor and `(value, err)` tuple convention. There is no
> `agent` alias; the examples here use the current names.

```lua
local ai = require("ai")

local response, err = ai.ask(conversation_id, text, {
    tools       = { "get_incident" }, -- ActiveTools subset
    temperature = 0.3,
    top_p       = 0.9,
    max_tokens  = 500,
})
-- response = { text = "...", usage = { input_tokens = …, output_tokens = …, total_tokens = … }, steps = n }

local names = ai.tools()       -- sorted tool names from the registry
local ok = ai.forget(conv_id)  -- drop stored history; true on success
```

`ai.ask` loads history from the configured `ConversationStore`, generates, and
appends the user turn plus the assistant's flattened text back to the store. A
history-save failure logs a warning through `hex/log` and still returns the
response — the model already answered, and the `(value, err)` convention never
returns a value together with an error. The module is created in the
provider's `Register` — installing a module is a binding-time concern, not I/O
— and the provider allocates a mutex around `Generate` by default, because a
`*lua.LState` is not safe for concurrent use by event-bus or HTTP handlers.
The Lua provider ships no `ConversationStore` of its own: with the default
wiring each `ai.ask` is single-turn, and multi-turn history only exists when
the consumer supplies `Store`.

### Escape hatch

Every alias is an identity alias, so `ai.Agent`, `ai.Call`, `ai.Result`
and friends interchange with their fantasy counterparts without
conversion, and the package tests assert exactly that. Anything hex does
not re-export stays reachable without abandoning the wrapper: the aliased
`Call` and `StreamCall` structs carry fantasy's per-call knobs directly
(`ProviderOptions`, `StopWhen`, `MaxRetries`, `OnRetry`, and the stream
callbacks on `StreamCall`), while fantasy's option helper functions
(`WithTemperature`, `WithToolChoice`, `WithStopConditions`,
`WithMaxRetries`, …), structured output (`LanguageModel.GenerateObject`),
and provider-defined tools are used by importing `charm.land/fantasy`
alongside hex's aliases or by resolving `ai.provider` from the container.
No fantasy type is copied or re-declared on hex's public surface: the
aliases are identity aliases, and the one unexported struct that holds an
agent (`agentBox`) exists solely to put the interface in an
`atomic.Pointer`.

## Context

`hex/ai` landed after the phased plan (the plan doc lists it among the
packages built outside the original phases): consumer apps needed LLM
calls from Go and from Lua scripts (`examples/ai-lua` is the Lua-side
reference), and nothing in the framework owned an LLM client.
Every cross-cutting capability that wraps a library (`hex/db`,
`hex/cache`, `hex/mcp`, `hex/telemetry`) reaches apps through a service
provider and embedded config; AI was the one area where the framework had
no position at all, leaving each app to choose and wire a vendor SDK, a
config namespace, and its own Lua glue.

The wrapper table in
`.agents/skills/add-hex-package/references/wrapped-libraries.md` requires
a documented reason for every wrapped dependency (this record), and
THIRD_PARTY_NOTICES points at that table for licensing provenance.

The layering mirrors ADR-0021's division for MCP: the framework owns the
transport and lifecycle, the application owns the meaning. `hex/ai` owns
the agent, provider selection, tool registry, and history plumbing; the
application owns prompts, tools, models, and what a conversation is for.
ADR-0021 listed `hex/ai` as a related package and described MCP as the
gap between "a hex app can call an LLM" and "an LLM client can call a hex
app"; this record is the missing half of that pair.

Concrete alternatives considered and rejected: making every app import a
vendor SDK directly (no shared config namespace, no default agent, no Lua
path, and provider lock-in inside app code), and building a hex-owned
agent loop (substantial work duplicating an actively maintained runtime,
with the vendor-churn burden on us).

## Consequences

- The dependency graph grows: `charm.land/fantasy` plus, transitively,
  `charmbracelet/openai-go` and `charmbracelet/anthropic-sdk-go`. The
  SDK trees are recorded as indirect dependencies and only compile into
  binaries whose app registers the matching driver subpackage; an app
  that never imports `hex/ai` compiles none of it.
- fantasy is pre-1.0 (`v0.x`). Minor releases may rename or reshape the
  types `hex/ai` aliases, which makes an upstream rename a breaking change
  in `hex/ai` too — alias identity is the point, so we cannot hide it
  behind a shim. Bumping the pin therefore requires reading fantasy's
  release notes and running the full test suite; it is not a routine
  `go get -u`.
- Only two provider drivers are surfaced: Anthropic and OpenAI. fantasy
  also ships `azure`, `bedrock`, `google`, `kronk`, `openaicompat`,
  `openrouter`, and `vercel`; any of them can be wired through a
  consumer-written `Factory`, but there is no hex subpackage, no embedded
  config block, and no `hex init --ai` value for them.
- The embedded config's `ai.settings` block is applied to the default
  agent as fantasy agent-level defaults: `hex/ai/provider` maps each key
  the merged config actually carries onto `fantasy.WithTemperature`,
  `fantasy.WithMaxOutputTokens`, `fantasy.WithTopP`, and
  `fantasy.WithTopK` at construction (CUE bounds: `temperature` 0–2,
  `max_output_tokens` ≥1, `top_p` 0–1, `top_k` ≥0). The TOML seeds
  `temperature=0.7` and `max_output_tokens=4096`; `top_p` and `top_k`
  stay unset unless a consumer sets them, and only present keys become
  options, so an unset key is not forced to zero. Per-call values (the
  Lua module forwards `temperature`, `top_p`, `max_tokens`; Go callers
  set `Call` fields) override the agent defaults, and `AgentOptions`
  passed to the provider are applied after the config-derived options,
  so they override `ai.settings` as well. Existing apps that never set
  `[settings]` therefore inherit these two seeded values instead of the
  vendor's unset defaults.
- Construction happens inside `Register`: config resolution, the factory
  call, model resolution, and agent build all run there, so a missing API
  key or model ID fails `app.Bootstrap` (which runs every provider's
  `Register`) with a clear error rather than surfacing later. The
  bindings themselves are lazy singletons over the already-built values.
  Both `hex/ai` providers therefore call `container.Make` inside
  `Register` — the Lua provider must resolve the shared environment
  before it can preload the module — which is a known deviation from the
  lazy-binding guidance in `AGENTS.md` that this record does not change.
- Multi-turn history is only as good as the installed store. The only
  shipped implementation is in-process memory
  (`ai.NewMemoryConversationStore`), so history is lost on restart and
  not shared across instances; there is no trimming or token-budget
  management. Persistence is deliberately not part of this decision:
  per-backend drivers (`ai/sqlite`, `ai/postgres`, later `ai/redis` and
  `ai/bbolt`) are tracked as TASK-95 and keep the `ConversationStore`
  interface unchanged.
- Of the two follow-ups recorded when this ADR landed, `ai.settings`
  wiring was resolved by TASK-91; the memory-only conversation store
  remains a deliberate limitation tracked as TASK-95.
- The Lua module surfaces a flattened result (`text`, `usage`, `steps`),
  not the full `Result` trace, and it has no streaming path: `ai.Stream`
  has fantasy's signature — it returns the final `*Result` — and
  incremental parts are delivered through callbacks on `StreamCall` that
  a Lua table cannot express. Lua callers see a blocking call.
- `hex/ai` does not re-export fantasy's option helpers beyond
  `WithSystemPrompt`/`WithTools`; temperature, max output tokens, top_p,
  and top_k are configured through `ai.settings` or `AgentOptions` (raw
  fantasy types) in the consumer's provider factory. Other knobs (tool
  choice, stop conditions, retries, penalties) stay on `AgentOptions`
  and per-call `Call` fields, not hex config.
