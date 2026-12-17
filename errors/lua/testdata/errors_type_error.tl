-- The stub declares code as a string; passing a number must fail Teal checking.
local errors = require("errors")

local def, err = errors.conflict(42, "bad code")

return def
