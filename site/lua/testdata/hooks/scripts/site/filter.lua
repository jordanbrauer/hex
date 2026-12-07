local site = require("site")

-- Scan-phase filters see every page before any body renders.
site.filter("entry.include", function(include, page)
  return include and page.flags.draft ~= true
end)

-- Site-phase filters reorder the corpus by returning the slug order.
site.filter("site.entries", function(slugs, ctx)
  local reversed = {}

  for i = #slugs, 1, -1 do
    reversed[#reversed + 1] = slugs[i]
  end

  return reversed
end)
