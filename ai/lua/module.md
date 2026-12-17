Call the application's default AI agent from Lua.

The module wraps the `ai.Agent` that hex/ai/provider builds, so a script uses
the same model, system prompt and tool registry the application does. The table,
the Teal stub and the hex(3) section all derive from this package's `New` call
(ADR-0026).

`ai.ask` sends one prompt and returns the assistant's flattened text, its token
usage and the number of agent steps. Passing a conversation id ties calls to a
`ConversationStore`: with one configured, the module loads the prior history,
appends the new turn and saves it back, so multi-turn scripts need no Lua-side
bookkeeping. The Lua provider ships no store of its own, so with the default
wiring every call is single-turn.

Every function returns the `(value, err)` tuple: the result and `nil` on
success, `nil` and a structured error table on failure. A conversation-store write failure is
the one exception to "an error means no value": the model already answered, so
`ai.ask` logs a warning and still returns the response.

Concurrency: a `*lua.LState` is not safe for concurrent use. When multiple
goroutines call `ai.ask` through the same environment (event-bus subscribers,
web request handlers), pass `Bindings.Mutex` so the module serialises the
`Generate` call.
