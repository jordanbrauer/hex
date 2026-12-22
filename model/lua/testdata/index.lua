local widgets = require("widgets")

local page, err = widgets.index({
    limit = 2,
    offset = 1,
    filters = {state = "draft", price_cents = 1200, name = "Sprocket"},
    sorts = {"-name", "price_cents"},
    include = {"customer", "items"},
})
assert(err == nil, tostring(err))
local rows = page.items
assert(#rows == 1, "rows len=" .. tostring(#rows))
assert(page.total == 1 and page.limit == 2 and page.offset == 1, "page metadata")
assert(rows[1].widget_id == "w1", "widget_id=" .. tostring(rows[1].widget_id))
assert(rows[1].label == "Sprocket Display", "label=" .. tostring(rows[1].label))
