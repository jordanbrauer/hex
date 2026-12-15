local site = require("site")

site.block("note", function(ctx)
  return '<aside class="watch-note">two</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="watch-filter">two</p>'
end)
