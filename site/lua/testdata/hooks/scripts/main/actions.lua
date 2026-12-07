local site = require("site")

site.action("build.before", function(ctx)
  hook_log = (hook_log or "") .. "before:" .. #ctx.entries .. ";"
end)

site.action("build.before", function(ctx)
  hook_log = (hook_log or "") .. "before2;"
end, 20)

site.action("build.after", function(ctx)
  hook_log = (hook_log or "") .. "after:" .. #ctx.entries .. ":" .. ctx.info.title .. ";"
end)

site.action("page.rendered", function(page)
  hook_log = (hook_log or "") .. "rendered:" .. page.slug .. ";"
end)
