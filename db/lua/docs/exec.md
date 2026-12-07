Execute a statement and return an `exec_result` record.

The record carries `rows_affected` and `last_insert_id` when the driver
reports them; a field is absent when the driver does not. Positional
arguments are placeholder values, converted the same way as `db.query`.

```lua
local result, err = db.exec(
    "INSERT INTO users (name, active) VALUES (?, ?)", "Alice", true)
if err ~= nil then
    error(err)
end

print(result.rows_affected, result.last_insert_id)
```

DDL statements and statements that change no rows report
`rows_affected = 0`; a driver that cannot supply a last insert ID omits
`last_insert_id`.
