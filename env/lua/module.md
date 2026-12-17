Report the application's runtime environment.

The module captures the environment when hex/lua/provider installs it —
usually from `*hex.App.Environment()` — so every read reports the value the
process started with. `env.name` exposes that value as a plain module field
for interpolation; `env.current()` returns it through the `(value, err)`
tuple, and the `is_*` predicates answer the common guards.

```lua
local env = require("env")

local name, err = env.current()
if err ~= nil then error(err) end

if env.is_production() then
    -- guard destructive writes
end

log.info("running", { env = env.name })
```

Every function returns the `(value, err)` tuple (ADR-0026): the result and
`nil` on success, `nil` and a structured error table on failure. The module has no failure
mode of its own — reading a captured value cannot fail — so the error slot is
always `nil`; argument and runtime errors are the only way a call can fail.
