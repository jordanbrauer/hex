Run a query and return its first row.

The row is a `{column = value}` table keyed by the query's column names.
`(nil, nil)` means the query matched no rows; `(nil, errTable)` means the call
failed. Use `nil` rather than `false` to test the result, because an empty
row table is never returned.

```lua
local user, err = db.query_one(
    "SELECT id, email FROM users WHERE id = ?", 1)
if err ~= nil then
    error(err)
end

if user ~= nil then
    print(user.email)
end
```

Positional arguments are placeholder values, converted the same way as
`db.query`. Rows after the first are ignored, so add `LIMIT 1` (or an
ordering) when the statement can match more than one row.
