Read and override application configuration.

The module wraps the `*config.Store` hex/config/provider loads from the
application's TOML + CUE layers, so scripts see exactly the values Go code
sees. Keys are dotted paths into a namespace: `<namespace>.<key.path>`.

```lua
local config = require("config")

local port, err = config.string("server.address")
if err ~= nil then error(err) end

local ok, err = config.set("app.name", "from a script")
```

Getters return the zero value for a missing key — that is not an error.
`config.set` writes a runtime override and surfaces conversion and CUE-schema
validation failures.

Every function returns the `(value, err)` tuple (ADR-0026): the result and
`nil` on success, `nil` and a structured error table on failure. A getter fails only when the
module has no store configured (a wiring mistake); a setter can also fail on a
bad value or a schema violation.
