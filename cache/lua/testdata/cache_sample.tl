-- Exercises the cache module's Lua surface: every function in the
-- generated cache/lua/cache.d.tl record is called with its declared
-- argument and return types, so a stub that drifts from the module
-- descriptor fails to type-check.
local cache = require("cache")

local value: string = cache.get("greeting")
local ok: boolean = cache.set("greeting", value, 60)
local n: integer = cache.increment("counter", 1)
local cleared: boolean = cache.clear()
local present: boolean = cache.has("greeting")
local removed: boolean = cache.delete("greeting")

if ok and cleared and present and removed then
    return n
end

return 0
