local site = require("site")

site.block("greeting", function(ctx)
  return "<p class=\"greeting\">Hello, " .. ctx.args .. "!</p>"
end)

site.block("badge", function(ctx)
  return "<span class=\"badge\">" .. ctx.body .. "</span>"
end)
