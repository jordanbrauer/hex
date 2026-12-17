Run `callback` inside one transaction and return its first return value.

The callback receives a `tx` table with the same `query`, `query_one` and
`exec` functions bound to the open transaction. It has no `transaction`
member: nested transactions are refused, so commit or roll back at the
outermost level only.

```lua
local value, err = db.transaction(function(tx)
    local user, err = tx.query_one(
        "SELECT id FROM users WHERE email = ?", "alice@example.com")
    if err ~= nil then
        error(err) -- rolls back
    end

    tx.exec("UPDATE counters SET n = n + 1 WHERE k = ?", "signups")

    return user.id
end)
```

Returning normally commits; throwing from the callback rolls back and
`db.transaction` returns `(nil, errTable)`. A returned `(nil, errTable)` tuple
is not a throw — it is ordinary script data, so commit it deliberately or
`error(...)` it to roll back. When the callback returns nothing, the value
is `true`; multiple return values collapse to the first.

Teal cannot infer an unannotated callback parameter and a `.d.tl` exports
only the module's own record, so a Teal script annotates the parameter as
`function(tx: db)`. The `db` record includes `transaction`, which the
runtime tx table does not, so do not call it there. Calling the outer
`db.transaction` from inside the callback starts an independent transaction
rather than a nested one — commit or roll back at the outermost level only.
