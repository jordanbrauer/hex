-- The generated stub declares log.info's value as a boolean: this script is
-- only valid if that type disappears from log/lua/log.d.tl.
local log = require("log")

local ok: string = log.info("hello")

return ok
