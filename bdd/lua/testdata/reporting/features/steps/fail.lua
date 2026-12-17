local errors = require("errors")

Given("^the record is reserved$", function()
  local err = errors.conflict(
    "widget.out_of_stock",
    "insufficient stock for {sku}",
    {
      fields = {
        { field = "sku", code = "min", message = "must order at least one" },
      },
    }
  ):with{
    sku = "A-1",
    requested = 3,
    available = 1,
  }

  error(err)
end)
