-- Exercises every function in the generated db/lua/db.d.tl record, and uses
-- the aux_exec_result record through inference: exec's return type is
-- `exec_result`, so `rows_affected`/`last_insert_id` must exist.
--
-- Teal cannot infer an unannotated callback parameter, so the transaction
-- callback parameter is annotated `db` — the only record a requiring script
-- can name (the tx table is typed as the module record; it has no
-- transaction member at runtime).
local db = require("db")

local rows = db.query("SELECT id, name FROM users WHERE active = ?", true)
local count: integer = #rows
local name: any = rows[1].name

local row = db.query_one("SELECT id, email FROM users WHERE id = ?", 1)
local email: any = row.email

local result = db.exec("UPDATE users SET name = ? WHERE id = ?", "Alice", 1)
local affected: integer = result.rows_affected
local inserted: integer = result.last_insert_id

local value: any = db.transaction(function(tx: db): any
    local inner = tx.query_one("SELECT COUNT(*) AS n FROM users")
    local n: any = inner.n
    tx.exec("UPDATE counters SET n = n + 1 WHERE k = ?", "users")
    return n
end)

if count > 0 and affected >= 0 and inserted >= 0 and value ~= nil
    and name ~= nil and email ~= nil then
    return count
end

return 0
