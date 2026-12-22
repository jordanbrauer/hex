local widgets = require("widgets")

local stored, err = widgets.store({
    id = "w1",
    name = "Sprocket",
    price_cents = 1200,
    status = "draft",
})
assert(err == nil, tostring(err))
assert(stored.id == "w1", "id=" .. tostring(stored.id))
assert(stored.name == "Sprocket", "name=" .. tostring(stored.name))
assert(stored.price_cents == 1200, "price_cents=" .. tostring(stored.price_cents))
assert(stored.status == "draft", "status=" .. tostring(stored.status))
assert(stored.secret == nil, "secret leaked")
assert(stored.created_at ~= nil and stored.created_at ~= "", "created_at missing")
assert(stored.updated_at ~= nil and stored.updated_at ~= "", "updated_at missing")

local page, indexErr = widgets.index({limit = 10, offset = 0})
assert(indexErr == nil, tostring(indexErr))
local listed = page.items
assert(#listed == 1, "index count=" .. tostring(#listed))
assert(listed[1].id == "w1", "index id=" .. tostring(listed[1].id))

local shown, showErr = widgets.show("w1")
assert(showErr == nil, tostring(showErr))
assert(shown.name == "Sprocket", "shown name=" .. tostring(shown.name))

local updated, updateErr = widgets.update("w1", {
    name = "Gear",
    price_cents = 1500,
    status = "draft",
})
assert(updateErr == nil, tostring(updateErr))
assert(updated.name == "Gear", "updated name=" .. tostring(updated.name))
assert(updated.price_cents == 1500, "updated price=" .. tostring(updated.price_cents))

local published, publishErr = widgets.publish({
    widget_ids = {"w1"},
    channel = "email",
})
assert(publishErr == nil, tostring(publishErr))
assert(published.channel == "email", "channel=" .. tostring(published.channel))
assert(#published.published == 1 and published.published[1] == "w1", "published ids mismatch")

local afterPublish, afterPublishErr = widgets.show("w1")
assert(afterPublishErr == nil, tostring(afterPublishErr))
assert(afterPublish.status == "published", "status=" .. tostring(afterPublish.status))

local _, destroyErr = widgets.destroy("w1")
assert(destroyErr == nil, tostring(destroyErr))

local missing, missingErr = widgets.show("w1")
assert(missing == nil, "destroyed widget still returned")
assert(missingErr ~= nil, "expected missing widget error")
