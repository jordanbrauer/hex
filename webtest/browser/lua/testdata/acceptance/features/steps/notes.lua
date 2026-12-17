-- Shared global-DSL steps composing portable and browser page objects.
local notes = require("pages.notes")
local browser = require("pages.browser")

Given("^I open the notes page$", function()
  state.page = notes.new()
end)

When("^I create a note titled \"([^\"]+)\" with body \"([^\"]+)\"$", function(title, body)
  state.page = state.page:create(title, body)
end)

Then("^the page shows \"([^\"]+)\"$", function(text)
  local el, err = state.page:find(".flash")
  if err ~= nil then
    error(err)
  end

  el:has_text(text)
end)

Then("^the page does not show \"([^\"]+)\"$", function(text)
  state.page:not_see(text)
end)

Then("^the page status is (\\d+)$", function(want)
  local got, err = state.page:status()
  if err ~= nil then
    error(err)
  end

  if got ~= tonumber(want) then
    error("status = " .. tostring(got) .. ", want " .. want)
  end
end)

Then("^the note list has (\\d+) cards$", function(want)
  state.page:cards():find(".note-card"):count(tonumber(want))
end)

Then("^the first note card links to \"([^\"]+)\"$", function(href)
  state.page:cards():find(".note-card"):first():find("a"):has_attribute_value("href", href)
end)

Given("^I open the browser interactions page$", function()
  state.page = browser.new()
end)

When("^I run the browser-only flow$", function()
  state.page:assert_browser_tier():run_browser_flow()
end)

Then("^the browser flow succeeded$", function()
  state.browser_flow = true
end)
