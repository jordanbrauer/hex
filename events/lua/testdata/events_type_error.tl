-- The generated stub declares events.emit's value as a boolean: this script
-- is only valid if that type disappears from events/lua/events.d.tl.
local events = require("events")

local ok: string = events.emit("app.ready")

return ok
