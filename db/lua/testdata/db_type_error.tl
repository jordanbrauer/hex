-- The generated stub declares db.exec's `sql` parameter as a string. A number
-- must fail type-checking, which proves the script is checked against the
-- committed stub rather than accepting arbitrary arguments.
local db = require("db")

local result = db.exec(42)

return result
