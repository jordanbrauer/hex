local site = require("site")

site.filter("markdown.html", function(html, page)
  return nil, {
    code = "widget.out_of_stock",
    kind = "conflict",
    message = "insufficient stock for A-1",
    visibility = "public",
    retryable = false,
    attrs = { sku = "A-1" },
  }
end)
