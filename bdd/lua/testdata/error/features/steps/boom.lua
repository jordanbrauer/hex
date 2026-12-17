local bdd = require("bdd")

local function explode()
  error("kaboom from lua")
end

local ok1, err1 = bdd.given("^the script fails inside a function$", function()
  explode()
end)
if not ok1 then error(err1) end

local ok2, err2 = bdd.given("^the bound Go function panics$", function()
  boom()
end)
if not ok2 then error(err2) end
