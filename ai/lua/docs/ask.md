Send one prompt to the application's default agent.

`conversation_id` keys the conversation history in the configured
`ConversationStore`; nothing else on the Lua side needs to track it. `text` is
the prompt.

The optional `opts` table carries per-call overrides, decoded with `lua/conv`:

- `temperature` (number) — sampling temperature.
- `top_p` (number) — nucleus sampling probability.
- `max_tokens` (integer) — output token budget for this call.
- `tools` (array of strings) — narrows the agent's tool set for this call to
  the named tools.

Unrecognised keys are ignored, so a script can carry extra metadata in the same
table. A recognised key with the wrong type is an error rather than a silent
default. The stub types `opts` as `{string:any}` for that reason: the recognised
keys are described here, not enforced by the Teal compiler.

```lua
local response, err = ai.ask("thread-42", "Summarise this incident.", {
    tools = { "get_incident" },
    temperature = 0.3,
    max_tokens = 500,
})
if err ~= nil then
    error(err)
end

print(response.text)
print(response.usage.total_tokens, response.steps)
```

The result is an `ai_response` record: `text` is the assistant's flattened
answer, `usage` is an `ai_usage` record with `input_tokens`, `output_tokens` and
`total_tokens`, and `steps` is the number of agent steps the run took.

With a `ConversationStore` configured, `ai.ask` loads the conversation's history
before generating and saves the user turn plus the assistant's answer
afterwards. A save failure is logged as a warning and the response is still
returned: the model already answered, and a storage hiccup must not lose the
answer or return a value together with an error.
