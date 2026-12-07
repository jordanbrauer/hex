# ai-lua-demo

Playground that boots the minimum hex application needed to drive
`hex/ai`'s default agent from Lua.

## Build & run

```bash
cd examples/ai-lua

# Single-turn ask (defaults to OpenAI gpt-4o-mini).
OPENAI_API_KEY=sk-... go run . ask.lua

# Swap to Anthropic.
AI_PROVIDER=anthropic AI_MODEL=claude-3-5-sonnet-20241022 \
  ANTHROPIC_API_KEY=sk-ant-... go run . ask.lua

# Read the script from stdin.
OPENAI_API_KEY=sk-... echo '
    local a = require("ai")
    local r, err = a.ask("s", "Say hi in one word.")
    print(err or r.text)
' | go run .

# See framework logs.
LOG_LEVEL=debug OPENAI_API_KEY=sk-... go run . ask.lua
```

## Scripts

- **`ask.lua`** — single call, prints response + usage stats.
- **`chat.lua`** — demonstrates multi-turn call shape (no store wired
  in this demo, so history isn't persisted between runs).
- **`tools.lua`** — introspects `ai.tools()`; empty here because
  the demo doesn't register any.

## Lua module surface

The module is `ai`; the pre-1.0 rename from `agent` (TASK-125) has no alias.
Every function returns the `(value, err)` tuple described in ADR-0026.

```lua
local ai = require("ai")

-- Basic ask.
local response, err = ai.ask("conversation_id", "prompt")

-- With options.
local response, err = ai.ask("conversation_id", "prompt", {
    tools        = { "tool_name", ... },   -- filter agent's registered tools
    temperature  = 0.7,
    max_tokens   = 500,
    top_p        = 0.95,
})

-- Response table.
--
--   response.text         string
--   response.usage.input_tokens         int
--   response.usage.output_tokens        int
--   response.usage.total_tokens         int
--   response.steps        int   (number of agent steps taken)

-- Introspect the tool registry (sorted names; empty when none are wired).
local names = ai.tools()

-- Clear a conversation's history (true when it is gone).
local ok = ai.forget("conversation_id")
```

## Wiring in your own app

```go
kernel.Register(
    &configprovider.Provider{Sources: ...},  // includes aiprovider.Configs()
    &luaprovider.Provider{},                 // hex/lua/provider
    &aiprovider.Provider{                    // hex/ai/provider
        Factories: map[string]aiprovider.Factory{
            openai.Name:    openai.Factory,
            anthropic.Name: anthropic.Factory,
        },
        Tools:    []ai.Tool{ /* your tools */ },
    },
    &ailuaprovider.Provider{                 // hex/ai/lua/provider
        Store: ai.NewMemoryConversationStore(),
    },
)
```

The AI/Lua provider resolves `"ai"` from the container, so
`hex/ai/provider` must register before `hex/ai/lua/provider`. Without a
shared `"lua"` environment it silently no-ops — which also means a
forgotten `hex/lua/provider` leaves `require("ai")` failing with no
startup error, so wire both. Any third-party provider that adds Lua
modules or globals does the same thing — resolve `"lua"`, call
`env.PreloadModule` / `env.SetGlobal` in its own Register.

The `Store` above is in-process memory: history is lost when the
process exits and is not shared between instances. Any
`ai.ConversationStore` implementation can take its place; persistent
drivers (sqlite, postgres, redis, bbolt) are tracked as TASK-95.
