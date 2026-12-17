local bdd = require("bdd")

local ok, err = bdd.step("^the suite identifies itself$", function()
  if state.expected ~= "beta" then
    error("beta local step saw expected = " .. tostring(state.expected))
  end
  if require("pages.badge").label ~= "beta-badge" then
    error("beta local page alias failed")
  end
end)
if not ok then
  error(err)
end
