-- The options record declares retryable as boolean; a string must fail Teal checking.
local errors = require("errors")

local def, err = errors.timeout("app.timeout", "slow", { retryable = "yes" })

return def
