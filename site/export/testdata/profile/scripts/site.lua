local site = require("site")

site.block("note", function(ctx)
  return '<aside class="lua-note" data-args="' .. ctx.args .. '">' .. ctx.body .. '</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="lua-filter">' .. page.slug .. '</p>'
end)
