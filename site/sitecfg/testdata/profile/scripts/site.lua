local site = require("site")

site.block("note", function(ctx)
  return '<aside class="profile-note" data-args="' .. ctx.args .. '">' .. ctx.body .. '</aside>'
end)

site.filter("markdown.html", function(html, page)
  return html .. '<p id="profile-filter">' .. page.slug .. '</p>'
end)
