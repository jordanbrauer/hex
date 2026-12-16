local widgets = require("widgets")

local value, err = widgets.store({
    widget_id = "bad",
    name = "",
    price_cents = -1,
    status = "nope",
})
assert(value == nil, "value should be nil on validation failure")
assert(err ~= nil, "expected validation error")
assert(string.find(err, "model Widget action store", 1, true), "missing model/action context: " .. err)
assert(string.find(err, "validation failed", 1, true), "missing validation message: " .. err)
assert(string.find(err, "name", 1, true), "missing name field: " .. err)
assert(string.find(err, "price_cents", 1, true), "missing price_cents field: " .. err)
assert(string.find(err, "status", 1, true), "missing status field: " .. err)

local publishValue, publishErr = widgets.publish({id = "w1", channel = "fax"})
assert(publishValue == nil, "publish value should be nil")
assert(publishErr ~= nil, "expected publish validation error")
assert(string.find(publishErr, "model Widget action publish", 1, true), "missing publish context: " .. publishErr)
assert(string.find(publishErr, "channel", 1, true), "missing channel field: " .. publishErr)
