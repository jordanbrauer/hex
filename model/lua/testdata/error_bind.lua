local widgets = require("widgets")

local missing, missingErr = widgets.show()
assert(missing == nil, "missing primary value should be nil")
assert(missingErr ~= nil, "expected missing primary error")
assert(string.find(tostring(missingErr), "model Widget action show", 1, true), "missing context: " .. tostring(missingErr))
assert(string.find(tostring(missingErr), "widget_id", 1, true), "missing primary name: " .. tostring(missingErr))

local wrong, wrongErr = widgets.show(42)
assert(wrong == nil, "wrong primary value should be nil")
assert(wrongErr ~= nil, "expected wrong primary error")
assert(string.find(tostring(wrongErr), "model Widget action show", 1, true), "missing context: " .. tostring(wrongErr))
assert(string.find(tostring(wrongErr), "want string", 1, true), "missing type mismatch: " .. tostring(wrongErr))

local field, fieldErr = widgets.store({
    widget_id = "w1",
    name = "Sprocket",
    price_cents = "many",
})
assert(field == nil, "bad field value should be nil")
assert(fieldErr ~= nil, "expected bad field error")
assert(string.find(tostring(fieldErr), "model Widget action store", 1, true), "missing context: " .. tostring(fieldErr))
assert(string.find(tostring(fieldErr), "price_cents", 1, true), "missing field path: " .. tostring(fieldErr))

local unknown, unknownErr = widgets.store({
    widget_id = "w1",
    name = "Sprocket",
    secret = "nope",
})
assert(unknown == nil, "unknown field value should be nil")
assert(unknownErr ~= nil, "expected unknown field error")
assert(string.find(tostring(unknownErr), "model Widget action store", 1, true), "missing context: " .. tostring(unknownErr))
assert(string.find(tostring(unknownErr), "unknown field", 1, true), "missing unknown field: " .. tostring(unknownErr))
assert(string.find(tostring(unknownErr), "secret", 1, true), "missing unknown field name: " .. tostring(unknownErr))

local missingInput, missingInputErr = widgets.store()
assert(missingInput == nil, "missing input value should be nil")
assert(missingInputErr ~= nil, "expected missing input error")
assert(string.find(tostring(missingInputErr), "model Widget action store", 1, true), "missing context: " .. tostring(missingInputErr))
