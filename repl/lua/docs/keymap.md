Bind a global interactive key to `fn`.

`key` uses lowercase names such as `ctrl-r`, `ctrl+o` (normalized to `ctrl-o`),
`tab`, `enter`, `esc`, or a single character. `fn` receives a context table
with `app_name`, `env`, `mode`, `modes`, and `models` counts (`models.count`
and `models.actions` when a catalog is configured). It may return a string to
append to the transcript; returning `nil` performs no output. A Lua error is
captured and shown in the REPL transcript.

```lua
local repl = require("repl")

local ok, err = repl.keymap("ctrl-r", function(ctx)
  return "mode: " .. ctx.mode
end)
if err ~= nil then error(err) end
```

Returns `true` and `nil` on success; `(nil, message)` when the key is invalid,
the callback is not a function, the key is already registered, or no keymap
registry is bound.
