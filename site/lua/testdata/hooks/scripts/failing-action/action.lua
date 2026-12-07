local site = require("site")

site.action("build.before", function(ctx)
  error("action boom")
end, 5)

site.action("build.before", function(ctx)
  hook_log = (hook_log or "") .. "ran;"
end, 10)
