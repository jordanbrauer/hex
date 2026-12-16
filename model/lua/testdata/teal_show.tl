local widgets = require("widgets")

local widget, err = widgets.show("w1")
assert(err == nil, tostring(err))
assert(widget.widget_id == "w1")
assert(widget.name == "Sprocket")
assert(widget.created_at == "2026-01-02T03:04:05Z")
assert(#widget.items == 1)
