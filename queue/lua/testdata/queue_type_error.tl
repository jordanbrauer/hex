-- The generated stub declares queue.publish's value as a string: this script
-- is only valid if that type disappears from queue/lua/queue.d.tl.
local queue = require("queue")

local id: integer = queue.publish("send_email", "{}")

return id
