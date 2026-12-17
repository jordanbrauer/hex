Write a runtime override for `key`.

The value is converted from Lua with lua/conv, so scalars, tables, and arrays
are all valid. When the namespace has a CUE schema, the override is validated
against it.

Returns `true` and `nil` on success; `(nil, errTable)` when conversion or
schema validation fails.
