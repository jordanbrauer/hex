Run a query and return every matching row.

Every row is a `{column = value}` table keyed by the query's column names, so
the shape follows the statement rather than a declared schema. An empty
result is an empty table, never `nil` — a query that matches nothing is not
an error, and `(nil, errTable)` always means the call itself failed.

The positional arguments after `sql` are placeholder values:

```lua
local rows, err = db.query(
    "SELECT id, name FROM users WHERE active = ? AND id > ?", true, 10)
if err ~= nil then
    error(err)
end

for _, row in ipairs(rows) do
    print(row.id, row.name)
end
```

Values travel through `lua/conv`: numbers arrive as integers or floats,
`nil` as SQL `NULL`, and tables as maps or slices. A value `lua/conv` cannot
represent is passed to the driver as its Lua string form.
