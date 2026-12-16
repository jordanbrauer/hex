local widgets = require("widgets")

local result, err = widgets.destroy("w2")
assert(err == nil, tostring(err))
assert(type(result) == "table", "result type=" .. type(result))
