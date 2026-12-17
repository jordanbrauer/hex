-- Exercises the ambient global Given/When/Then/Step declarations without
-- require("bdd").
global state: {string:any}

Given("^I have (\\d+)$", function(count: string)
  state.count = tonumber(count)
end)

When("^I press:$", function(rows: { {string} })
  state.rows = rows
end, { table = true })

Then("^I see \"([^\"]+)\"$", function(text: string)
  state.text = text
end)

Step("^anything$", function()
end)

local opts: step_options = { docstring = false, table = false }
Given("^typed options$", function()
end, opts)
