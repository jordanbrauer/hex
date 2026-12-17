Write an `INFO` record.

`attrs` is an optional table of structured key/value fields, converted with
lua/conv.

```lua
local ok, err = log.info("user signed in", { user = "alice" })
```

Returns `true` and `nil` on success. A missing or non-string message, or an
`attrs` argument that is not a table, returns `(nil, errTable)`.
