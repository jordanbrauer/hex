local widgets = require("widgets")

local value, err = widgets.show("w1")
assert(value == nil, "denied value should be nil")
assert(err ~= nil, "expected policy denial")
assert(string.find(tostring(err), "model Widget action show", 1, true), "missing context: " .. tostring(err))
assert(string.find(tostring(err), "denied by policy", 1, true), "missing denial message: " .. tostring(err))
