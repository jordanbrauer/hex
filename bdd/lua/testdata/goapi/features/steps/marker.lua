local bdd = require("bdd")

local function register(expr, fn)
  local ok, err = bdd.step(expr, fn)
  if not ok then error(err) end
end

register([[^I set the Lua marker to "([^"]+)"$]], function(value)
  state.marker = value
end)

register([[^the Lua marker is "([^"]+)"$]], function(want)
  if state.marker ~= want then
    error("marker = " .. tostring(state.marker) .. ", want " .. want)
  end
end)
