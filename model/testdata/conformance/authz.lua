local widgets = require("conformance_widgets")
local action = AUTHZ_ACTION
local value, err

if action == "store" then
  value, err = widgets.store({
    id = "w1",
    name = "Sprocket",
    price_cents = 1200,
    status = "draft",
    customer_id = "c1",
  })
elseif action == "index" then
  value, err = widgets.index({ limit = 1 })
elseif action == "publish" then
  value, err = widgets.publish({ id = "w1" })
else
  error("unknown authz action " .. tostring(action))
end

if AUTHZ_EXPECT_SUCCESS then
  assert(value ~= nil and err == nil, "expected success, got " .. tostring(err))
else
  assert(value == nil, "expected nil value on error, got " .. tostring(value))
  assert(err ~= nil, "expected an error table")
end

AUTHZ_RESULT = value or err
