local site = require("site")

-- Without site/provider there is no "site.hooks" binding: registration must
-- report the missing binding rather than silently dropping the hook.
local ok, err = site.filter("markdown.html", function(html, page)
  return html
end)

assert(ok ~= nil, tostring(err))
