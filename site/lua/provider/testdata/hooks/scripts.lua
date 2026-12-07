local site = require("site")

site.block("span", function(ctx)
  return "<span class=\"lua\">" .. ctx.args .. "</span>"
end)

site.filter("markdown.html", function(html, page)
  hook_log = (hook_log or "") .. "filtered:" .. page.slug .. ";"
  return html .. "<!-- lua-hook -->"
end)
