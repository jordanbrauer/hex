local widgets = require("widgets")

local widget, err = widgets.show("w1")
assert(err == nil, tostring(err))
assert(widget.widget_id == "w1", "widget_id=" .. tostring(widget.widget_id))
assert(widget.name == "Sprocket", "name=" .. tostring(widget.name))
assert(widget.secret == nil, "secret leaked")
print(widget.name)
