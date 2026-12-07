-- The hook name is a string in the generated stub; a number must be a Teal
-- type error rather than a silently accepted argument.
local site = require("site")

return site.filter(42, function(html: any, page: any): any
    return html
end, 20)
