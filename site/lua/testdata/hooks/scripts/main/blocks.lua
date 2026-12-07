local site = require("site")

-- Blocks keep working next to filters: the same module installs both.
site.block("greeting", function(ctx)
  return "<p class=\"greeting\">Hello, " .. ctx.args .. "!</p>"
end)
