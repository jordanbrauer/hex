-- Exercises every function in the generated site/lua/site.d.tl record and
-- checks the (boolean, string) return tuples. The callback types come from the
-- stub; the page and site_context records describe the tables a callback
-- receives (see hex(3) TYPES and docs/wiki/content/hooks.md).
local site = require("site")

local blocked, block_err = site.block("greeting", function(ctx: any): string
    return "<p>hello</p>"
end)

local filtered, filter_err = site.filter("markdown.html", function(html: any, page: any): any
    return html
end, 20)

local acted, action_err = site.action("build.after", function(context: any)
end)

local ok: boolean = blocked and filtered and acted

if ok and block_err == nil and filter_err == nil and action_err == nil then
    return "registered"
end

return ""
