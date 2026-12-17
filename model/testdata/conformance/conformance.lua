local widgets = require("conformance_widgets")
local scenario = CONFORMANCE_SCENARIO

if scenario == "readonly" then
  local value, err = widgets.store({
    id = "w1",
    name = "Sprocket",
    price_cents = 1200,
    status = "draft",
    customer_id = "c1",
  })
  assert(value ~= nil and err == nil, "store failed: " .. tostring(err))
  assert(value.customer ~= nil and value.customer.id == "c1" and value.customer.name == "Customer",
    "customer relation=" .. tostring(value.customer))
  assert(value.computed == "server-computed", "computed=" .. tostring(value.computed))
  assert(value.created_at == "2026-01-02T03:04:05Z", "created_at=" .. tostring(value.created_at))
  assert(value.secret == nil, "secret leaked: " .. tostring(value.secret))
  CONFORMANCE_RESULT = true
  return
end

local value, err

if scenario == "validation" then
  value, err = widgets.store({
    id = "bad",
    name = "",
    price_cents = -1,
    status = "nope",
  })
elseif scenario == "not_found" then
  value, err = widgets.show("missing")
elseif scenario == "conflict" or scenario == "hook_failure" or scenario == "transaction_failure" then
  value, err = widgets.store({
    id = "w1",
    name = "Sprocket",
    price_cents = 1200,
    status = "draft",
    customer_id = "c1",
  })
elseif scenario == "policy_denial" then
  value, err = widgets.show("w1")
else
  error("unknown scenario " .. tostring(scenario))
end

assert(value == nil, "expected nil value on error, got " .. tostring(value))
assert(err ~= nil, "expected an error table")
CONFORMANCE_RESULT = err
