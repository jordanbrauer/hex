local bdd = require("bdd")

local ok, err = bdd.step("^the suite identifies itself$", function()
  if state.expected ~= "gamma" then
    error("gamma local step saw expected = " .. tostring(state.expected))
  end
  if require("pages.badge").label ~= "gamma-badge" then
    error("gamma local page alias failed")
  end
end)
if not ok then
  error(err)
end
