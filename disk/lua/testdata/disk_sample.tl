-- Exercises the disk module's Lua surface: every function in the generated
-- disk/lua/disk.d.tl record is called with its declared argument and return
-- types, so a stub that drifts from the module descriptor fails to
-- type-check.
--
-- The handle record is reached through inference: the only type a requiring
-- script can name is the module record, so disk.mount's `disk_handle` return
-- is exercised through the handle's own operations.
local disk = require("disk")

local ok: boolean = disk.put("notes/hello.txt", "hello")
local body: string = disk.get("notes/hello.txt")
local present: boolean = disk.exists("notes/hello.txt")
local entries: {string} = disk.list("notes")
local root: {string} = disk.list("")
local n: integer = disk.size("notes/hello.txt")
local href: string = disk.url("notes/hello.txt")
local removed: boolean = disk.delete("notes/hello.txt")

local media = disk.mount("media")
local mediaPut: boolean = media.put("avatars/42.png", "png")
local mediaBody: string = media.get("avatars/42.png")
local mediaPresent: boolean = media.exists("avatars/42.png")
local mediaEntries: {string} = media.list("")
local mediaSize: integer = media.size("avatars/42.png")
local mediaHref: string = media.url("avatars/42.png")
local mediaRemoved: boolean = media.delete("avatars/42.png")

if ok and present and removed and #body > 0 and #entries > 0 and #root > 0 and n > 0
    and mediaPut and mediaPresent and mediaRemoved and #mediaBody > 0
    and #mediaEntries > 0 and mediaSize > 0 then
    return n + mediaSize
end

if href == "" or mediaHref == "" then
    return #entries + #mediaEntries
end

return 0
