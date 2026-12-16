local widgets = require("widgets")
if widgets.store ~= nil then error("store should be absent") end
local widget, err = widgets.show("w1")
if err ~= nil then error(err) end
if widget.name ~= "Sprocket" then error("name=" .. tostring(widget.name)) end
local manual = require("manual")
if manual.hello() ~= "hi" then error("manual missing") end
