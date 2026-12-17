Step([[^I set the Lua marker to "([^"]+)"$]], function(value)
  state.marker = value
end)

Then([[^the Lua marker is "([^"]+)"$]], function(want)
  if state.marker ~= want then
    error("marker = " .. tostring(state.marker) .. ", want " .. want)
  end
end)
