local widgets = require("widgets")
local widget, err = widgets.show("w1")
if err ~= nil then error(err) end
print(widget.name)
