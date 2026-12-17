Register a `:`-prefixed colon command with a description for `:help`.

`name` is the command name without the leading colon, `description` is shown by
`:help` and command completion, and `fn` receives `(ctx, args)` — the session
context table and an array of string arguments. It may return a markup string
to append to the transcript; a Lua error is captured and shown in the error
area. Commands have no aliases through this API; register Go-side commands
through a `repl/lua` scope when aliases or usage metadata are needed.

```lua
local repl = require("repl")

local ok, err = repl.command("model_brief", "Show model counts", function(ctx, args)
  return "<bold>models</bold>: " .. tostring(ctx.models.count or 0)
end)
if err ~= nil then error(err) end
```

Returns `true` and `nil` on success; `(nil, errTable)` for an empty/duplicate
name, a name reserved by a built-in command, a non-function callback, or an
unconfigured command registry.
