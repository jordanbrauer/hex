Step("^the suite identifies itself$", function()
  if state.expected ~= "gamma" then
    error("gamma local step saw expected = " .. tostring(state.expected))
  end
  if require("pages.badge").label ~= "gamma-badge" then
    error("gamma local page alias failed")
  end
end)
