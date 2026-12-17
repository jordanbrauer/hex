local errors = require("errors")

local conflict

Given("^a structured conflict error is built in Lua$", function()
  local def = errors.conflict("widget.out_of_stock", "insufficient stock for {sku}")
  conflict = def:with{ sku = "A-1", requested = 3 }

  local ok, raised = pcall(function()
    errors.raise(conflict)
  end)
  assert(not ok, "errors.raise did not raise")
  assert(type(raised) == "table", "raised value is not an error table")
  assert(raised.code == "widget.out_of_stock", "raised code=" .. tostring(raised.code))
  assert(errors.is(raised, def), "errors.is did not match the definition")
end)

Then("^the step observes its code kind message and attributes$", function()
  assert(tostring(conflict) == "insufficient stock for A-1", "message=" .. tostring(conflict))
  assert(conflict.code == "widget.out_of_stock")
  assert(conflict.kind == "conflict")
  assert(conflict.attrs.sku == "A-1")
  assert(conflict.attrs.requested == 3)
end)
