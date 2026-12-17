Emit an application event from a script.

The module wraps the application's event emitter — `*hex.App`, which
delegates to its `*events.Bus` — so a Lua-emitted event reaches every Go
subscriber registered with `app.On`. The optional `payload` is converted with
lua/conv first: a Lua table arrives as `map[string]any` or `[]any`, a scalar
as its Go equivalent.

```lua
local events = require("events")

local ok, err = events.emit("user.created", { id = 1, name = "alice" })
if err ~= nil then error(err) end

-- no payload
local ok, err = events.emit("app.ready")
```

Emitting is one-way: Lua cannot subscribe to events yet. Go subscribers run
synchronously as part of `emit`, so a failing subscriber surfaces as the
call's error.

Every function returns the `(value, err)` tuple (ADR-0026): `true` and `nil`
on success, `nil` and a structured error table on failure.
