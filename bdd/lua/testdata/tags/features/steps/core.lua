local bdd = require("bdd")

local ok, err = bdd.given("^a tagged step works$", function()
  state.tagged = true
end)
if not ok then error(err) end
