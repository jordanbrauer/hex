-- The generated stub declares config.string's value as a string: this script
-- is only valid if that type disappears from config/lua/config.d.tl.
local config = require("config")

local n: integer = config.string("server.address")

return n
