Return a handle table for the disk configured as `name`.

The handle has the same `get`, `put`, `delete`, `exists`, `list`, `url`, and
`size` operations as the module, bound to the named disk rather than the
default, and every call returns the same `(value, err)` tuple:

```lua
local disk = require("disk")

local ok, err = disk.put("notes/hello.txt", "hello")   -- default disk
if err ~= nil then error(err) end

local media, err = disk.mount("media")
if err ~= nil then error(err) end

local uploaded, err = media.put("avatars/42.png", png)
if err ~= nil then error(err) end
```

The name is one of the application's configured disks, and the set is fixed at
boot. An unknown name returns `(nil, errTable)`; it never falls back to the
default disk, so a typo cannot write to the wrong backend.
