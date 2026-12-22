local widgets = require("widgets")

local page, err = widgets.index()
assert(err == nil, tostring(err))
local rows = page.items
assert(#rows == 1, "rows len=" .. tostring(#rows))
assert(rows[1].widget_id == "w1", "widget_id=" .. tostring(rows[1].widget_id))
