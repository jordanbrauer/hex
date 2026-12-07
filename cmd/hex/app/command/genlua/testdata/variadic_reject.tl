-- The generated stub types sum's tail as integer, so a string argument must
-- fail type-checking instead of compiling.
local probe = require("probe")

local total, err = probe.sum(10, "two")
