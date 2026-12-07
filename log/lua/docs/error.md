Write an `ERROR` record.

`attrs` is an optional table of structured key/value fields, converted with
lua/conv. Errors are commonly passed through the attributes table:

```lua
local ok, err = log.error("request failed", { path = path, err = tostring(err) })
```

Returns `true` and `nil` on success.
