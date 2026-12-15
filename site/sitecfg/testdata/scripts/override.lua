local site = require("site")

site.block("note", function(ctx)
  return '<aside class="override-note">' .. ctx.body .. '</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="override-filter">' .. page.slug .. '</p>'
end)
