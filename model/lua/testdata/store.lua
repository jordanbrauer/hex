local widgets = require("widgets")

local widget, err = widgets.store({
    widget_id = "w2",
    name = "Gear",
    price_cents = 500,
    status = "draft",
    customer_id = "c1",
    label = "Gear Label",
    blob = "aGk=",
})
assert(err == nil, tostring(err))
assert(widget.widget_id == "w2", "widget_id=" .. tostring(widget.widget_id))
assert(widget.name == "Gear", "name=" .. tostring(widget.name))
assert(widget.label == "Gear Label", "label=" .. tostring(widget.label))
assert(widget.blob == "aGk=", "blob=" .. tostring(widget.blob))
assert(widget.secret == nil, "secret leaked")
assert(widget.computed == "", "computed=" .. tostring(widget.computed))
