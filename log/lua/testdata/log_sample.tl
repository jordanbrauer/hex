-- Exercises the log module's Lua surface: every function in the generated
-- log/lua/log.d.tl record is called with its declared argument and return
-- types, so a stub that drifts from the module descriptor fails to
-- type-check.
local log = require("log")

local debugged: boolean = log.debug("d")
local informed: boolean = log.info("i", { user = "alice", count = 42 })
local warned: boolean = log.warn("w", { ms = 823 })
local failed: boolean = log.error("e")

if debugged and informed and warned and failed then
    return 1
end

return 0
