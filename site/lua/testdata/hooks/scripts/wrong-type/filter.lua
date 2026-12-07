local site = require("site")

site.filter("markdown.html", function(html, page)
  return 42
end)
