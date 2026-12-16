local widgets = require("widgets")

local missing, missingErr = widgets.show()
assert(missing == nil, "missing primary value should be nil")
assert(missingErr ~= nil, "expected missing primary error")
assert(string.find(missingErr, "model Widget action show", 1, true), "missing context: " .. missingErr)
assert(string.find(missingErr, "widget_id", 1, true), "missing primary name: " .. missingErr)

local wrong, wrongErr = widgets.show(42)
assert(wrong == nil, "wrong primary value should be nil")
assert(wrongErr ~= nil, "expected wrong primary error")
assert(string.find(wrongErr, "model Widget action show", 1, true), "missing context: " .. wrongErr)
assert(string.find(wrongErr, "want string", 1, true), "missing type mismatch: " .. wrongErr)

local field, fieldErr = widgets.store({
    widget_id = "w1",
    name = "Sprocket",
    price_cents = "many",
})
assert(field == nil, "bad field value should be nil")
assert(fieldErr ~= nil, "expected bad field error")
assert(string.find(fieldErr, "model Widget action store", 1, true), "missing context: " .. fieldErr)
assert(string.find(fieldErr, "price_cents", 1, true), "missing field path: " .. fieldErr)

local unknown, unknownErr = widgets.store({
    widget_id = "w1",
    name = "Sprocket",
    secret = "nope",
})
assert(unknown == nil, "unknown field value should be nil")
assert(unknownErr ~= nil, "expected unknown field error")
assert(string.find(unknownErr, "model Widget action store", 1, true), "missing context: " .. unknownErr)
assert(string.find(unknownErr, "unknown field", 1, true), "missing unknown field: " .. unknownErr)
assert(string.find(unknownErr, "secret", 1, true), "missing unknown field name: " .. unknownErr)

local missingInput, missingInputErr = widgets.store()
assert(missingInput == nil, "missing input value should be nil")
assert(missingInputErr ~= nil, "expected missing input error")
assert(string.find(missingInputErr, "model Widget action store", 1, true), "missing context: " .. missingInputErr)
