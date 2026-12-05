local wiki = require("wiki")

wiki.block("span", function(ctx)
  return "<span class=\"lua\">" .. ctx.args .. "</span>"
end)
