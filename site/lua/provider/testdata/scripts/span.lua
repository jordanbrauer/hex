local site = require("site")

site.block("span", function(ctx)
  return "<span class=\"lua\">" .. ctx.args .. "</span>"
end)
