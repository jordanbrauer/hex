local widgets = require("widgets")

local value, err = widgets.store({
    id = "bad",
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

local publishValue, publishErr = widgets.publish({
    channel = "fax",
})
assert(publishValue == nil, "publish value should be nil")
assert(publishErr ~= nil, "expected publish validation error")
assert(string.find(tostring(publishErr), "model Widget action publish", 1, true), "missing publish context: " .. tostring(publishErr))
assert(string.find(tostring(publishErr), "widget_ids", 1, true), "missing widget_ids field: " .. tostring(publishErr))
assert(string.find(tostring(publishErr), "channel", 1, true), "missing channel field: " .. tostring(publishErr))

local stored, storeErr = widgets.store({
    id = "w3",
    name = "Rollback Widget",
    price_cents = 100,
    status = "draft",
})
assert(storeErr == nil, tostring(storeErr))
assert(stored.id == "w3", "stored id=" .. tostring(stored.id))

local _, rollbackErr = widgets.publish({
    widget_ids = {"w3", "missing"},
    channel = "sms",
})
assert(rollbackErr ~= nil, "expected missing widget error")
assert(string.find(tostring(rollbackErr), "model Widget action publish", 1, true), "missing publish context: " .. tostring(rollbackErr))

local afterRollback, afterErr = widgets.show("w3")
assert(afterErr == nil, tostring(afterErr))
assert(afterRollback.status == "draft", "rollback failed; status=" .. tostring(afterRollback.status))

local _, firstPublishErr = widgets.publish({
    widget_ids = {"w3"},
    channel = "email",
})
assert(firstPublishErr == nil, tostring(firstPublishErr))

local conflictValue, conflictErr = widgets.publish({
    widget_ids = {"w3"},
    channel = "email",
})
assert(conflictValue == nil, "conflict value should be nil")
assert(conflictErr ~= nil, "expected conflict error")
assert(string.find(tostring(conflictErr), "model Widget action publish", 1, true), "missing conflict context: " .. tostring(conflictErr))
assert(string.find(tostring(conflictErr), "already published", 1, true), "missing conflict detail: " .. tostring(conflictErr))
