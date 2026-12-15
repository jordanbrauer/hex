local site = require("site")

site.block("note", function(ctx)
  return '<aside class="watch-note">one</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="watch-filter">one</p>'
end)
