---
title: AI
summary: "The thin wrapper around charm.land/fantasy: aliases, the default agent, typed tools and the tool registry, conversation stores, provider factories, config, and the Lua ai module."
aliases: [hex/ai, ai, llm, agent, fantasy, ai tools, ai provider, conversation store]
tags: [reference, ai]
verified_until: 2027-06-08
infobox:
  package: "`hex/ai`"
  subpackages: "`hex/ai/openai`, `hex/ai/anthropic`, `hex/ai/provider`, `hex/ai/lua`, `hex/ai/lua/provider`"
  config: "`ai.*` ([[Configuration]])"
  related: "[[MCP]], [[Lua bindings]], [[Configuration]], [[Providers]]"
---

# AI

`hex/ai` is a thin, opinionated wrapper around
[charm.land/fantasy](https://pkg.go.dev/charm.land/fantasy), pinned at
`v0.35.2` (ADR-0025, `docs/adr/0025-hex-ai-wraps-charm-fantasy.md`). It gives a
hex application one import path for LLM interactions, a container-bound default
agent, and per-provider subpackages that stay decoupled from hex's core: a
consumer using only OpenAI never compiles the Anthropic SDK tree, and vice
versa.

The wrapper follows the same pattern as the rest of the framework: [[HTTP
server|hex/web]] owns the server and the app defines routes; `hex/ai` owns the
agent wiring and the app writes prompts and tools. `fantasy` owns everything
protocol-shaped.

## When to use it

- To call a language model from an app without importing a vendor SDK.
- To expose one default agent to handlers, commands, and Lua scripts.
- To define typed tools with JSON schemas derived from Go structs.
- To keep multi-turn history behind the `ConversationStore` interface.
- To switch providers or models with config instead of a refactor.

Do not use it as a prompt-management or retrieval framework. It does not
chunk, embed, or index documents, and it does not trim or summarize history for
you. Those are application concerns; retrieval belongs to [[Search]] or
[[Database]] with your own schema.

## What hex owns, what fantasy owns

| Concern | Owner |
|---|---|
| One import path, aliases, option helpers | `hex/ai` |
| Process-wide default agent and `Generate`/`Prompt`/`Stream` | `hex/ai` |
| Typed tool construction and the tool registry | `hex/ai` |
| Conversation storage interface and the memory store | `hex/ai` |
| Provider factories, config, and the service provider | `hex/ai/openai`, `hex/ai/anthropic`, `hex/ai/provider` |
| The Lua `ai` module | `hex/ai/lua`, `hex/ai/lua/provider` |
| The agent loop, tool execution, streaming, retries, usage | fantasy |
| Message/content JSON and per-vendor clients | fantasy |

Everything protocol-shaped is fantasy's. If a capability is missing from the
hex surface, `ai.Agent` is a type alias for `fantasy.Agent`, so the underlying
API is reachable without losing the wrapper's types.

## The mental model

```text
config ai.provider / ai.model
  └─ Factory (openai.Factory, anthropic.Factory, …)
        └─ fantasy.Provider ── LanguageModel(id) ──► fantasy.Agent
                                                       ├─ tools (ToolRegistry)
                                                       ├─ settings (temperature, …)
                                                       └─ Generate / Stream

hex/ai/provider: binds "ai.provider", "ai", "ai.tools"; installs the default
hex/ai/lua/provider: installs the "ai" module against the shared Lua environment
```

A `Provider` is the backend (OpenAI, Anthropic, …); a `LanguageModel` is one
model from it; an `Agent` is the configured caller that runs a `Call` or a
`StreamCall`. The provider builds one agent at Register, attaches the tool
registry and settings, installs it as the package default, and binds it.

## Aliases and helpers

The core surface is fantasy by identity (Go's `=` aliases), so a value from
either side is the same type:

| Alias | Underlying type |
|---|---|
| `Agent` | `fantasy.Agent` |
| `Provider` | `fantasy.Provider` |
| `LanguageModel` | `fantasy.LanguageModel` |
| `Tool` | `fantasy.AgentTool` |
| `Call`, `StreamCall` | `fantasy.AgentCall`, `fantasy.AgentStreamCall` |
| `Result`, `StepResult` | `fantasy.AgentResult`, `fantasy.StepResult` |
| `Message`, `MessagePart` | `fantasy.Message`, `fantasy.MessagePart` |
| `ToolCall`, `ToolResponse`, `ToolInfo`, `ToolChoice` | fantasy's corresponding types |
| `Usage` | `fantasy.Usage` |
| `AgentOption` | `fantasy.AgentOption` |

`NewAgent(model, opts...)` wraps `fantasy.NewAgent` verbatim.
`WithSystemPrompt` and `WithTools` are re-exported option helpers.

## The default agent

There is one process-wide default agent:

| Symbol | Behaviour |
|---|---|
| `SetDefault(a Agent)` | Installs `a`; safe from any goroutine, last write wins. |
| `Default() Agent` | The current default, or nil. |
| `Generate(ctx, Call)` | Runs a `Call` on the default. |
| `Prompt(ctx, string)` | Shorthand for `Generate` with just a prompt. |
| `Stream(ctx, StreamCall)` | Runs a `StreamCall` on the default. |
| `ErrNoDefaultAgent` | Returned by the calls above when no default is installed. |

`hex/ai/provider` installs the default during `Register` and clears it in
`Shutdown`, so repeated bootstraps and tests do not see stale state. Callers
that use the package-level helpers before Bootstrap must call `SetDefault`
themselves; the alternative is to resolve `"ai"` from the [[Container]] and use
the agent handle directly.

## Tools

`NewTool[Input]` builds a typed tool. The input struct produces a JSON schema by
reflection; the handler runs when the model calls it. A **handler error is
critical**: the agent stops the turn immediately. `Stream` returns the error;
`Generate` returns the steps collected so far with a nil error, and the model
never sees the failure. To give the model a recoverable tool error, return
`ai.ToolResponse{Type: "text", Content: message, IsError: true}` — that value is
fed back as the tool's result and the loop continues.

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/ai"
)

type WeatherInput struct {
	Location string `json:"location" description:"City name"`
	Units    string `json:"units" enum:"celsius,fahrenheit"`
}

func main() {
	weather := ai.NewTool(
		"get_weather",
		"Look up the current weather for a location.",
		func(ctx context.Context, in WeatherInput, call ai.ToolCall) (ai.ToolResponse, error) {
			return ai.ToolResponse{Type: "text", Content: in.Location + " 21C"}, nil
		},
	)

	fmt.Println(weather.Info().Name)
}
```

| Input tag | Effect |
|---|---|
| `json:"name"` | Property name. |
| `description:"…"` | Property description shown to the model. |
| `enum:"a,b"` | Restricts a string to the listed values. |

`NewParallelTool` is the same constructor with a parallel-safety marker: tools
built with it may run concurrently with other parallel tools in one generation
step. Ordinary tools always run sequentially.

## The tool registry

`ToolRegistry` looks tools up by name so code that dispatches by string — the
Lua module today, a future MCP bridge, an HTTP tool proxy — can resolve the
registry from the container instead of importing the agent:

| Method | Meaning |
|---|---|
| `Get(name)` | `(Tool, bool)`. |
| `Names()` | Every name, sorted. |
| `All()` | Every tool, in `Names` order. |

`NewToolRegistry(tools...)` returns a mutable, thread-safe
`MemoryToolRegistry`; `Add` replaces silently, `Remove` ignores missing names.
The registry's contents are independent of what an agent has attached: the
provider constructs the agent with the full registry (see below), and a
`Call.ActiveTools` (or the Lua `tools` option) narrows the set per call.

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/ai"
)

func main() {
	lookup := ai.NewTool("lookup_user", "Look up a user by email",
		func(ctx context.Context, in struct {
			Email string `json:"email" description:"user email"`
		}, call ai.ToolCall) (ai.ToolResponse, error) {
			return ai.ToolResponse{Type: "text", Content: "Ada"}, nil
		})

	registry := ai.NewToolRegistry(lookup)
	fmt.Println(registry.Names())
}
```

With no tools, the provider builds an empty registry and attaches nothing.

## Conversation stores

`ConversationStore` persists multi-turn history keyed by a caller-chosen
opaque ID — a Slack thread timestamp, a chat session UUID, an HTTP session
token:

| Method | Contract |
|---|---|
| `Load(ctx, id)` | The ordered history; an unknown ID is an empty slice and nil error. |
| `Save(ctx, id, messages)` | Replaces the conversation's history. |
| `Delete(ctx, id)` | Removes it; a missing ID is not an error. |

Implementations must be safe for concurrent use: one goroutine reading history
while another appends a new turn must not corrupt state.

`NewMemoryConversationStore` is the only implementation the framework ships. It
copies messages in and out, but it is **in-process only**: history disappears
with the process, is not shared between instances, and nothing trims it or
enforces a token budget. Use it for tests and single-instance apps that can
afford to lose history. A durable store is application code behind the same
interface — the framework does not ship SQLite, Postgres, Redis, or bbolt
drivers yet.

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/ai"
)

type auditStore struct {
	inner ai.ConversationStore
}

func (s auditStore) Load(ctx context.Context, id string) ([]ai.Message, error) {
	return s.inner.Load(ctx, id)
}

func (s auditStore) Save(ctx context.Context, id string, messages []ai.Message) error {
	return s.inner.Save(ctx, id, messages)
}

func (s auditStore) Delete(ctx context.Context, id string) error {
	return s.inner.Delete(ctx, id)
}

func main() {
	store := auditStore{inner: ai.NewMemoryConversationStore()}

	history, err := store.Load(context.Background(), "thread-42")
	if err != nil {
		panic(err)
	}

	fmt.Println(len(history))
}
```

Callers drive the loop: load history, append the new turn, call the agent, save
the merged slice. `hex/ai/lua` does exactly that around `ai.ask`.

## Providers and factories

Each provider subpackage exports a `Factory` and a `Name`:

| Package | `Name` | Config it reads |
|---|---|---|
| `hex/ai/openai` | `"openai"` | `ai.openai.api_key`, `base_url`, `organization`, `project` |
| `hex/ai/anthropic` | `"anthropic"` | `ai.anthropic.api_key`, `base_url` |

A factory constructs a `fantasy.Provider` from the config store. The provider
then calls `LanguageModel(ctx, ai.model)` to get the model instance. API keys
fall back to environment variables when the config value is empty:
`OPENAI_API_KEY` and `ANTHROPIC_API_KEY`. `hex init --ai <provider>` scaffolds
the factory map and the environment binding. The `Factories` map in the wiring
example below shows the registration shape.

## Provider wiring

```go
package main

import (
	"context"
	"fmt"

	"github.com/jordanbrauer/hex/ai"
	"github.com/jordanbrauer/hex/ai/anthropic"
	"github.com/jordanbrauer/hex/ai/openai"
	aiprovider "github.com/jordanbrauer/hex/ai/provider"
)

func main() {
	lookup := ai.NewTool("lookup_user", "Look up a user by email",
		func(ctx context.Context, in struct {
			Email string `json:"email" description:"user email"`
		}, call ai.ToolCall) (ai.ToolResponse, error) {
			return ai.ToolResponse{Type: "text", Content: "Ada"}, nil
		})

	provider := &aiprovider.Provider{
		Factories: map[string]aiprovider.Factory{
			openai.Name:    openai.Factory,
			anthropic.Name: anthropic.Factory,
		},
		Tools: []ai.Tool{lookup},
	}

	fmt.Println(len(provider.Tools))
}
```

In a real app the provider is passed to `kernel.Register` after
`hex/config/provider` (which must contribute `aiprovider.Configs()`). The
provider's fields:

| Field | Default | Meaning |
|---|---|---|
| `Factories` | required | Provider name → factory; an empty map is an error. |
| `Tools` | none | Shorthand for a memory registry built from these tools. |
| `Registry` | built from `Tools` | The tool registry; bound so downstream providers can look tools up. `Tools` is ignored when this is set. |
| `Binding` | `"ai"` | Container key for the agent. |
| `ProviderBinding` | `"ai.provider"` | Container key for the `fantasy.Provider`. |
| `RegistryBinding` | `"ai.tools"` | Container key for the `ToolRegistry`. |
| `Namespace` | `"ai"` | Config namespace. |
| `AgentOptions` | none | Extra fantasy options, applied **last**. |
| `Configure` | none | Hook after the agent is built, before it becomes the default. |

The agent is assembled from config in this order, and later wins:

```text
ai.settings (temperature, max_output_tokens, top_p, top_k)
  └─ Provider.AgentOptions
        └─ per-call values (ai.Call.Temperature, Lua opts.temperature, …)
```

`Shutdown` clears the package default if it still points at this provider's
agent. Register `hex/ai/provider` before `hex/ai/lua/provider`: the Lua provider
resolves the `"ai"` binding in its Register.

## Configuration

```toml
# config/ai.toml
provider = "openai"
model = "gpt-4o-mini"
system_prompt = "You are a concise assistant."

[settings]
temperature = 0.7
max_output_tokens = 4096
# top_p = 0.9
# top_k = 40

[openai]
# api_key = ""        # prefer OPENAI_API_KEY
# base_url = ""
# organization = ""
# project = ""
```

| Key | Required | Meaning |
|---|---|---|
| `ai.provider` | yes | A key in the factory map. |
| `ai.model` | yes | Model ID passed to `LanguageModel`. |
| `ai.system_prompt` | no | Prepended to every call. |
| `ai.settings.temperature` | no | 0.0–2.0 agent default. |
| `ai.settings.max_output_tokens` | no | Output budget (≥ 1). |
| `ai.settings.top_p` | no | 0.0–1.0, unset unless configured. |
| `ai.settings.top_k` | no | ≥ 0, unset unless configured. |
| `ai.openai.*`, `ai.anthropic.*` | no | Per-provider client settings; only the block matching `provider` is read. |

The framework defaults ship `temperature = 0.7` and
`max_output_tokens = 4096`, with no `provider` or `model`; an application must
set both. A missing key, an unknown factory name, or a language model the
provider rejects fails `Register` with a message naming the config path.

## Lua

`hex/ai/lua` exposes the default agent as the `ai` module. Install it with
`hex/ai/lua/provider` after both `hex/lua/provider` and `hex/ai/provider`:

```go
package main

import (
	"fmt"

	"github.com/jordanbrauer/hex/ai"
	ailuaprovider "github.com/jordanbrauer/hex/ai/lua/provider"
)

func main() {
	provider := &ailuaprovider.Provider{
		Store: ai.NewMemoryConversationStore(),
	}

	fmt.Println(provider.Store != nil)
}
```

The provider resolves the agent and registry, builds the module descriptor, and
installs it on the shared Lua environment. Without a bound `"lua"` environment
it is a silent no-op, so an app can use `hex/ai` without Lua. Its fields are
`LuaBinding`, `AgentBinding`, `RegistryBinding`, `ModuleName`, `Registry`,
`Store`, and `Mutex`. [[Lua scripting and REPL]] walks the wiring end to end.

```lua
local ai = require("ai")

local response, err = ai.ask("thread-42", "Summarise this incident.", {
  tools = { "lookup_user" },
  temperature = 0.3,
  max_tokens = 500,
})
if err ~= nil then
  error(err)
end

print(response.text)
print(response.usage.total_tokens, response.steps)
```

`ai.ask(conversation_id, text, opts)` is one call:

| Piece | Meaning |
|---|---|
| `conversation_id` | Keys the history in the configured store. |
| `opts.temperature`, `opts.top_p` | Per-call sampling overrides. |
| `opts.max_tokens` | Per-call output budget. |
| `opts.tools` | Narrows the agent's tools to the named ones. |
| Response `text` | The assistant's flattened answer. |
| Response `usage` | `input_tokens`, `output_tokens`, `total_tokens`. |
| Response `steps` | Number of agent steps the run took. |

Unrecognised option keys are ignored, so a script can carry extra metadata in
the same table; a recognised key with the wrong type is an error. Every function
follows the module-wide `(value, err)` convention, and `ai.tools()` returns the
registry's sorted names while `ai.forget(id)` drops a conversation's history.

With a store configured, `ai.ask` loads history before generating and saves the
user turn plus the assistant's answer afterwards. A **save failure is logged as
a warning and the answer is still returned**: the model already answered, and a
storage hiccup must not lose it or return a value together with an error. With
no store, each call is a fresh single turn.

`*lua.LState` is not thread-safe. When goroutines may call `ai.ask` through the
same environment (event handlers, web requests), the provider's `Mutex` guards
every `Generate`; when it is nil the provider allocates one. `Bindings.Context`
defaults to `context.Background()`; pass a per-call context when you need
cancellation. See [[Lua bindings]] for descriptor and stub conventions.

## Failure modes

| Situation | Result |
|---|---|
| `Generate`/`Prompt`/`Stream` with no default | `ai: no default agent (install hex/ai/provider or call ai.SetDefault)` |
| `Factories` empty | `ai/provider: Factories map is empty (…)` |
| `ai.provider` unset | `ai/provider: ai.provider is unset` |
| `ai.provider` names no factory | `ai/provider: no factory registered for "x" (known: […])` |
| `ai.model` unset | `ai/provider: ai.model is unset` |
| Provider rejects the model | `ai/provider: language model "x": …` |
| API key missing | the factory's own error, e.g. `ai/openai: api_key missing …` |
| Tool handler returns an error | critical: `Stream` returns it; `Generate` ends the turn with a nil error and the model never sees the failure |
| Tool handler returns `ToolResponse{IsError: true}` | a recoverable tool error the model sees; the loop continues |
| Conversation store save fails in `ai.ask` | warning logged; the answer is returned |
| `ai.tools()` with no registry | empty table, nil error |
| `ai.forget()` with no store | succeeds; there is no history to drop |

## Threading and ownership

- The default agent is process-wide and installed with a last-write-wins
  `SetDefault`; two apps in one process share it. Tests that bootstrap twice
  rely on `Shutdown` clearing it.
- `MemoryConversationStore` and `MemoryToolRegistry` are safe for concurrent
  use. A custom `ConversationStore` must be too.
- A hex agent is configured once and called per request; per-call options are
  the way to vary temperature or tools without rebuilding it. Whether concurrent
  `Generate` calls on the same agent are safe is fantasy's contract, not the
  wrapper's: hex serializes only the Lua path, where one `*lua.LState` is shared.
- Tool handlers run inside the generation loop. A slow tool delays that
  generation; use `NewParallelTool` only for handlers that are actually
  independent.
- The Lua module serializes calls through one mutex because the state is shared;
  a Go caller can call the agent concurrently without that lock.

## References

- GoDoc: [`hex/ai`](https://pkg.go.dev/github.com/jordanbrauer/hex/ai),
  [`hex/ai/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/ai/provider),
  [`hex/ai/openai`](https://pkg.go.dev/github.com/jordanbrauer/hex/ai/openai),
  [`hex/ai/anthropic`](https://pkg.go.dev/github.com/jordanbrauer/hex/ai/anthropic),
  [`hex/ai/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/ai/lua)
- ADR-0025 (`docs/adr/0025-hex-ai-wraps-charm-fantasy.md`) — the wrapper
  boundary and what stays fantasy's.
- Upstream: [charm.land/fantasy](https://pkg.go.dev/charm.land/fantasy)
- Tests: `ai/ai_test.go`, `ai/provider/provider_test.go`, `ai/lua/lua_test.go`
- Example: `examples/ai-lua` boots the minimum app needed to drive the module.
- Related: [[MCP]], [[Lua bindings]], [[Configuration]], [[Providers]],
  [[Container]]
