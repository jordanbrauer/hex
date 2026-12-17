Read and write the application's SQL database from Lua.

The module wraps the `*sql.DB` that hex/db/provider opens, so a script uses
the same connection, pool and dialect the application does. It never opens a
connection of its own and exposes no driver or connection object — the
provider owns those (ADR-0026).

Rows are dynamic: every result row is a `{column = value}` table whose keys
follow the query's columns, so no schema declaration is needed on the Lua
side. Column values arrive as Lua numbers, strings, booleans or `nil` (SQL
`NULL`); `query` returns an array table (possibly empty) and `query_one`
returns one row or `nil`.

Positional arguments after the SQL text are placeholder values, converted
with `lua/conv`: numbers become integers or floats, strings and booleans pass
through, `nil` becomes SQL `NULL`, and tables become maps or slices. `?` and
`$1` placeholders are passed to the driver verbatim, so the dialect is
whatever hex/db/provider was configured with.

Every function returns the `(value, err)` tuple: the result and `nil` on
success, `nil` and a structured error table on failure. `query_one` reports "no match" as
`(nil, nil)`, which is how a script distinguishes "absent" from "broken".

`db.transaction` runs its callback against one transaction: the callback
receives a `tx` table with `query`, `query_one` and `exec`, and a thrown
error rolls the transaction back. The tx table has no `transaction` member,
so nested transactions are refused.
