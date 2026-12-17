-- Exercises the generated bdd stub's authoring functions.
local bdd = require("bdd")

local given_ok, given_err = bdd.given("^I have (\\d+)$", function(count: string)
end, { docstring = false, table = false })

local when_ok, when_err = bdd.when("^I press:$", function(rows: { {string} })
end, { table = true })

local then_ok, then_err = bdd["then"]("^I see \"([^\"]+)\"$", function(text: string)
end)

local step_ok, step_err = bdd.step("^anything$", function()
end)

if given_ok and when_ok and then_ok and step_ok then
  return "registered"
end

return tostring(given_err) .. tostring(when_err) .. tostring(then_err) .. tostring(step_err)
