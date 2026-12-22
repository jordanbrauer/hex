local widgets = require("widgets")

local page, err = widgets.index({
    limit = 2,
    offset = 1,
    filters = {state = "draft"},
    sorts = {"-name"},
    include = {"customer"},
})
assert(err == nil)
local rows = page.items
assert(#rows >= 0)
assert(rows[1].widget_id == "w1")
assert(page.total >= 0)

local widget, showErr = widgets.show("w1", {"customer"})
assert(showErr == nil)
assert(widget.customer.id == "c1")
