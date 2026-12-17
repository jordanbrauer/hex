Subscribe a callback to a REPL UI lifecycle event.

`event` is one of `start`, `submit`, `mode.change`, `reset`, or `shutdown`.
`fn` receives an event table with `name`, `input`, `mode`, and `error` (a
string when a submission failed, otherwise `nil`). The callback return value is
ignored; a Lua error or a non-nil second return string is surfaced in the REPL
transcript. App-domain events belong to the `events` module instead.

```lua
local repl = require("repl")

local ok, err = repl.on("submit", function(ev)
  if ev.error ~= nil then
    print("failed: " .. ev.error)
  end
end)
if err ~= nil then error(err) end
```

Keep lifecycle callbacks fast and non-blocking; the update loop invokes them
synchronously.

Returns `true` and `nil` on success; `(nil, errTable)` for an unknown event, a
non-function callback, or an unconfigured hook registry.
