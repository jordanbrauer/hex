Write structured log records at one of four levels.

The module forwards to hex/log's package-level functions, which write through
`slog.Default`. The message is the first argument; the optional second
argument is a table of key/value attributes rendered as structured fields.
Names follow slog's convention (`user`, `db_ms`, …), values are converted with
lua/conv, and a value the converter cannot represent (a function, say) falls
back to its Lua string form rather than failing the call.

```lua
local log = require("log")

local ok, err = log.info("user signed in", { user = "alice", admin = false })
if err ~= nil then error(err) end
```

Every function returns the `(value, err)` tuple (ADR-0026): `true` and `nil`
on success, `nil` and a structured error table on failure. A call fails when the message is
missing or not a string, or when `attrs` is present but is not a table — a
typo in the attributes argument fails loudly instead of logging nothing.
