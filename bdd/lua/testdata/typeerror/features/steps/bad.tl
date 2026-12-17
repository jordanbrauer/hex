-- Deliberately ill-typed: assigning a string to a number must fail suite load.
local bdd = require("bdd")

local wrong: number = "not a number"

local ok, err = bdd.given("^a broken Teal step$", function()
end)
if not ok then
  error(err)
end

return wrong
