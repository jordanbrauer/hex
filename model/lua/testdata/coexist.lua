local widgets = require("widgets")
local manual = require("manual")

assert(manual.hello() == "hi manual", "manual module missing")
local widget, err = widgets.show("w1")
assert(err == nil, tostring(err))
assert(widget.name == "Sprocket", "widget.name=" .. tostring(widget.name))
