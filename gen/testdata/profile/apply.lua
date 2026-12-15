local site = require("site")

site.block("cli-note", function(ctx)
  return '<aside class="cli-note">' .. ctx.args .. '</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="cli-filter">' .. page.slug .. '</p>'
end)
