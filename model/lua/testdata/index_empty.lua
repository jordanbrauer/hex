local widgets = require("widgets")

local page, err = widgets.index()
assert(err == nil, tostring(err))
assert(page.items ~= nil, "page.items missing")
assert(type(page.items) == "table", "page.items type=" .. type(page.items))
assert(#page.items == 0, "page.items len=" .. tostring(#page.items))
assert(page.total == 0 and page.offset == 0, "page metadata")
