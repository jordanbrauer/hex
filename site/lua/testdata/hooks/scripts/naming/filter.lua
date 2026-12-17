local site = require("site")

-- Registration misuse is reported as (nil, message) rather than silently
-- dropping the hook.

local ok, err = site.filter("nope", function(value, ctx)
  return value
end)
assert(ok == nil and err ~= nil, "unknown hook name was accepted")
assert(string.find(tostring(err), "unknown hook"), "unknown hook message: " .. tostring(err))

ok, err = site.filter("build.after", function(ctx) end)
assert(ok == nil and err ~= nil, "action hook accepted as a filter")
assert(string.find(tostring(err), "action"), "wrong-kind message: " .. tostring(err))

ok, err = site.action("markdown.html", function(ctx) end)
assert(ok == nil and err ~= nil, "filter hook accepted as an action")
assert(string.find(tostring(err), "filter"), "wrong-kind message: " .. tostring(err))

ok, err = site.filter("markdown.html", function(html, page)
  return html
end, "high")
assert(ok == nil and err ~= nil, "non-integer priority was accepted")
assert(string.find(tostring(err), "priority"), "priority message: " .. tostring(err))
