local widgets = require("widgets")

local widget, err = widgets.store({
    id = "run1",
    name = "Run Widget",
    price_cents = 900,
    status = "draft",
})
assert(err == nil, tostring(err))
assert(widget.name == "Run Widget", tostring(widget.name))
print(widget.name)
