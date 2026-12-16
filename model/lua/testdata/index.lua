local widgets = require("widgets")

local rows, err = widgets.index({limit = 2, offset = 1})
assert(err == nil, tostring(err))
assert(#rows == 1, "rows len=" .. tostring(#rows))
assert(rows[1].widget_id == "w1", "widget_id=" .. tostring(rows[1].widget_id))
assert(rows[1].label == "Sprocket Display", "label=" .. tostring(rows[1].label))
