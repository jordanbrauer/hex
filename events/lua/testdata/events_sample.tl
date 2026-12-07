-- Exercises the events module's Lua surface: every function in the generated
-- events/lua/events.d.tl record is called with its declared argument and
-- return types, so a stub that drifts from the module descriptor fails to
-- type-check.
local events = require("events")

local created: boolean = events.emit("user.created", { id = 1, name = "alice" })
local ready: boolean = events.emit("app.ready")

if created and ready then
    return 1
end

return 0
