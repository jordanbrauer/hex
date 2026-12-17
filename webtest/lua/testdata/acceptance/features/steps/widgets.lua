-- Shared global-DSL steps composing a plain Lua page object and actions.
local widgets = require("pages.widgets")

Given("^I open the widgets page$", function()
  state.page = widgets.new()
end)

When("^I sign in with token \"([^\"]+)\" and create a widget named \"([^\"]+)\" with description \"([^\"]+)\"$", function(token, name, description)
  state.page = state.page:sign_in_and_create(token, name, description)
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

Then("^the page lists the widget \"([^\"]+)\"$", function(name)
  state.page:cards():find(".widget-card"):has_text(name)
end)

Then("^the widget list has (\\d+) cards$", function(want)
  state.page:cards():find(".widget-card"):count(tonumber(want))
end)

Then("^the first widget card links to \"([^\"]+)\"$", function(href)
  state.page:cards():find(".widget-card"):first():find("a"):has_attribute_value("href", href)
end)
