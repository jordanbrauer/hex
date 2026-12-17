local widgets = require("widgets")

local value, err = widgets.store({
    widget_id = "bad",
    name = "",
    price_cents = -1,
    status = "nope",
})
assert(value == nil, "value should be nil on validation failure")
assert(err ~= nil, "expected validation error")
assert(string.find(tostring(err), "model Widget action store", 1, true), "missing model/action context: " .. tostring(err))
assert(string.find(tostring(err), "validation failed", 1, true), "missing validation message: " .. tostring(err))
assert(string.find(tostring(err), "name", 1, true), "missing name field: " .. tostring(err))
assert(string.find(tostring(err), "price_cents", 1, true), "missing price_cents field: " .. tostring(err))
assert(string.find(tostring(err), "status", 1, true), "missing status field: " .. tostring(err))
assert(err.code == "invalid_argument", "code=" .. tostring(err.code))
assert(err.kind == "invalid_argument", "kind=" .. tostring(err.kind))
assert(err.attrs ~= nil and err.attrs.model == "Widget" and err.attrs.action == "store", "attrs missing model/action: " .. tostring(err.attrs))
assert(type(err.fields) == "table" and #err.fields == 3, "fields=" .. tostring(err.fields))

local publishValue, publishErr = widgets.publish({id = "w1", channel = "fax"})
assert(publishValue == nil, "publish value should be nil")
assert(publishErr ~= nil, "expected publish validation error")
assert(string.find(tostring(publishErr), "model Widget action publish", 1, true), "missing publish context: " .. tostring(publishErr))
assert(string.find(tostring(publishErr), "channel", 1, true), "missing channel field: " .. tostring(publishErr))
