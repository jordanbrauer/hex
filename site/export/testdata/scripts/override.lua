local site = require("site")

site.block("note", function(ctx)
  return '<aside class="override-script" data-args="' .. ctx.args .. '">override</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="lua-filter">' .. page.slug .. '</p>'
end)
