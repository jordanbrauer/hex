local site = require("site")

site.filter("markdown.html", function(html, page)
  boom()
end)
