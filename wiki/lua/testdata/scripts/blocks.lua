local wiki = require("wiki")

wiki.block("greeting", function(ctx)
  return "<p class=\"greeting\">Hello, " .. ctx.args .. "!</p>"
end)

wiki.block("badge", function(ctx)
  return "<span class=\"badge\">" .. ctx.body .. "</span>"
end)
