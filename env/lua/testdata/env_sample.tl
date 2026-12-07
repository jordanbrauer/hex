-- Exercises the env module's Lua surface: the module field and every
-- function in the generated env/lua/env.d.tl record are read with their
-- declared types, so a stub that drifts from the module descriptor fails to
-- type-check.
local env = require("env")

local name: string = env.name
local current: string = env.current()
local development: boolean = env.is_development()
local test: boolean = env.is_test()
local production: boolean = env.is_production()

if development or test or production or #name > 0 or #current > 0 then
    return 1
end

return 0
