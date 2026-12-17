Construct, inspect, and raise structured errors from Lua.

`require("errors")` mirrors `hex/errors` for Lua scripts. Error definitions
are runtime values built with the `snake_case` kind helpers (`invalid`,
`unauthorized`, `forbidden`, `not_found`, `conflict`, `rate_limited`,
`timeout`, `unavailable`, `internal`, and `new`) — application codes are not
generated as one function per code. Error values are immutable structured
tables with `code`, `kind`, `message`, `attrs`, `fields`, `details`,
`retryable`, and `visibility`, and a metatable providing `__tostring` plus
`:with(attrs)` and `:wrap(cause)`.

```lua
local errors = require("errors")

local ErrOutOfStock = errors.conflict(
    "widget.out_of_stock",
    "insufficient stock for {sku}"
)

local ok, err = widgets.reserve("A-1", 3)
if not ok then
    return nil, ErrOutOfStock:with{
        sku = "A-1",
        requested = 3,
        available = 1,
    }
end
```

Every module function follows the `(value, err)` convention (ADR-0026): the
result and `nil` on success, `nil` and a structured error table on failure.
Lua error tables convert back to canonical Go `*errors.Error` values at module
and boundary seams; Go module errors convert to the same structured tables, so
`err ~= nil` and `tostring(err)` keep working across the pre-1.0 string→table
ABI change. Use `err.message` (or `tostring(err)`) where string code previously
assumed an error was a plain string.

The static `errors` module is a hand-written descriptor, distinct from
programmatically generated model/action modules. It is installed by
`hex/lua/provider` alongside the other foundational modules.
