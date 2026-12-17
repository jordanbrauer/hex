Emit event `name`, with an optional `payload`.

Go subscribers registered for the event receive the payload as their first
argument; Lua tables arrive as `map[string]any` / `[]any`. Subscribers run
synchronously, so their error becomes this call's error.

Returns `true` and `nil` on success; `(nil, errTable)` when no emitter is
configured, the name is missing or not a string, or a subscriber fails.
