local widgets = require("widgets")

local value, err = widgets.store({
    widget_id = "w2",
    name = "Gear",
    price_cents = 500,
    status = "draft",
})
assert(value == nil, "failed create value should be nil")
assert(err ~= nil, "expected create failure")
assert(string.find(tostring(err), "model Widget action store", 1, true), "missing context: " .. tostring(err))
assert(string.find(tostring(err), "create failed", 1, true), "missing failure message: " .. tostring(err))
