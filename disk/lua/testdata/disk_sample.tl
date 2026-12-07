-- Exercises the disk module's Lua surface: every function in the generated
-- disk/lua/disk.d.tl record is called with its declared argument and return
-- types, so a stub that drifts from the module descriptor fails to
-- type-check.
local disk = require("disk")

local ok: boolean = disk.put("notes/hello.txt", "hello")
local body: string = disk.get("notes/hello.txt")
local present: boolean = disk.exists("notes/hello.txt")
local entries: {string} = disk.list("notes")
local root: {string} = disk.list("")
local n: integer = disk.size("notes/hello.txt")
local href: string = disk.url("notes/hello.txt")
local removed: boolean = disk.delete("notes/hello.txt")

if ok and present and removed and #body > 0 and #entries > 0 and #root > 0 and n > 0 then
    return n
end

if href == "" then
    return #entries
end

return 0
