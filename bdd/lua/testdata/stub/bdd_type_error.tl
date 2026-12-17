-- The stub declares expr as string; passing a number must fail Teal checking.
local bdd = require("bdd")

local ok, err = bdd.given(42, function()
end)

return ok
