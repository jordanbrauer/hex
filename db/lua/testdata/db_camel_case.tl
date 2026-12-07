-- The descriptor names the single-row function query_one (ADR-0026's
-- snake_case rule). The old queryOne spelling must not type-check.
local db = require("db")

local row = db.queryOne("SELECT 1 AS n")

return row
