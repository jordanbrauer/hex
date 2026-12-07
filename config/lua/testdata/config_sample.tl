-- Exercises the config module's Lua surface: every function in the generated
-- config/lua/config.d.tl record is called with its declared argument and
-- return types, so a stub that drifts from the module descriptor fails to
-- type-check.
local config = require("config")

local address: string = config.string("server.address")
local maxOpen: integer = config.int("db.pool.max_open")
local debug: boolean = config.bool("app.debug")
local ratio: number = config.float("http.ratio")
local timeout: number = config.duration("http.timeout")
local mirrors: {string} = config.string_slice("app.mirrors")
local updated: boolean = config.set("app.name", "from teal")
local has: boolean = config.has("app.debug")
local namespaces: {string} = config.namespaces()

if debug and updated and has and maxOpen > 0 and #address > 0
    and #mirrors > 0 and #namespaces > 0 and timeout > 0 and ratio >= 0 then
    return 1
end

return 0
