local widgets = require("widgets")

local widget, err = widgets.update("w2", {
    name = "Gear Updated",
    price_cents = 600,
    status = "published",
})
assert(err == nil, tostring(err))
assert(widget.widget_id == "w2", "widget_id=" .. tostring(widget.widget_id))
assert(widget.name == "Gear Updated", "name=" .. tostring(widget.name))
assert(widget.price_cents == 600, "price_cents=" .. tostring(widget.price_cents))
