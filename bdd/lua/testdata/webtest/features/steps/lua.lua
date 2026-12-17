local bdd = require("bdd")

local ok, err = bdd.step("^a Lua step ran alongside the web steps$", function()
  state.web_step_ran = true
end)
if not ok then error(err) end
