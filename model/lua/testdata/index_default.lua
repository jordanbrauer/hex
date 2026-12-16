local widgets = require("widgets")

local rows, err = widgets.index()
assert(err == nil, tostring(err))
assert(#rows == 1, "rows len=" .. tostring(#rows))
assert(rows[1].widget_id == "w1", "widget_id=" .. tostring(rows[1].widget_id))
