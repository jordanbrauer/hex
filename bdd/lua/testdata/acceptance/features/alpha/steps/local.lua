local bdd = require("bdd")

local ok, err = bdd.step("^the suite identifies itself$", function()
  if state.expected ~= "alpha" then
    error("alpha local step saw expected = " .. tostring(state.expected))
  end
  if require("pages.badge").label ~= "alpha-badge" then
    error("alpha local page alias failed")
  end
end)
if not ok then
  error(err)
end
