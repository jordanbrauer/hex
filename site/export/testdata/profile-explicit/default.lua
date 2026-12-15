local site = require("site")

site.block("note", function(ctx)
  return '<aside class="default-script">default</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="default-filter">default</p>'
end)
