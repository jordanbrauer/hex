-- Exercises the queue module's Lua surface: every function in the generated
-- queue/lua/queue.d.tl record is called with its declared argument and return
-- types, so a stub that drifts from the module descriptor fails to
-- type-check.
local queue = require("queue")

local id: string = queue.publish("send_email", '{"to":"a@b.c"}')

if #id > 0 then
    return 1
end

return 0
