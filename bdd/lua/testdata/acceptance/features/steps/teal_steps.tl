-- Teal steps for the acceptance fixture: type-check against the ambient
-- global declarations without require("bdd").
local format = require("actions.format")
local tagged = require("pages.tagged")

global state: {string:any}

When("^the Teal step records \"([^\"]+)\"$", function(value: string)
  state.teal = value
end)

Then("^the Teal state is \"([^\"]+)\"$", function(want: string)
  local got = tostring(state.teal)
  if got ~= want then
    error("teal state = " .. got .. ", want " .. want)
  end
end)

Step("^the Teal action wraps \"([^\"]+)\" as \"([^\"]+)\"$", function(value: string, want: string)
  local got = format.wrap(value)
  if got ~= want then
    error("wrapped = " .. got .. ", want " .. want)
  end
end)

When("^the tagged Teal page labels \"([^\"]+)\" as \"([^\"]+)\"$", function(name: string, want: string)
  local got = tagged.label(name)
  if got ~= want then
    error("labeled = " .. got .. ", want " .. want)
  end
end)
