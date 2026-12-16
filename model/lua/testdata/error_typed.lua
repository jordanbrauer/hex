local widgets = require("widgets")

local missing, missingErr = widgets.show("missing")
assert(missing == nil, "show value should be nil")
assert(missingErr ~= nil, "expected not-found error")
assert(string.find(missingErr, "model Widget action show", 1, true), "missing show context: " .. missingErr)
assert(string.find(missingErr, "widget missing", 1, true), "missing repository message: " .. missingErr)

local conflict, conflictErr = widgets.publish({id = "conflict", channel = "email"})
assert(conflict == nil, "publish value should be nil")
assert(conflictErr ~= nil, "expected conflict error")
assert(string.find(conflictErr, "model Widget action publish", 1, true), "missing publish context: " .. conflictErr)
assert(string.find(conflictErr, "already published", 1, true), "missing conflict message: " .. conflictErr)
