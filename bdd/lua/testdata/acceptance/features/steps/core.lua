-- Shared Lua steps for the acceptance fixture tree.
local bdd = require("bdd")

local function register(expr, fn, opts)
  local ok, err = bdd.step(expr, fn, opts)
  if not ok then
    error("register " .. expr .. ": " .. tostring(err))
  end
end

register([[^I start with (\d+) items$]], function(count)
  state.count = tonumber(count)
end)

register([[^I add (\d+) items$]], function(delta)
  state.count = (state.count or 0) + tonumber(delta)
end)

register([[^the item count is (\d+)$]], function(want)
  local got = state.count
  if got ~= tonumber(want) then
    error("item count = " .. tostring(got) .. ", want " .. want)
  end
end)

register([[^I describe the item:$]], function(doc)
  state.description = doc
end, { docstring = true })

register([[^the description is "(.*)"$]], function(want)
  if state.description ~= want then
    error("description = " .. tostring(state.description) .. ", want " .. want)
  end
end)

register([[^I fill the profile from:$]], function(rows)
  state.rows = rows
end, { table = true })

register([[^the profile has name "([^"]+)" and role "([^"]+)"$]], function(name, role)
  local rows = state.rows
  if rows == nil or #rows ~= 3 then
    error("rows = " .. tostring(rows and #rows))
  end
  if rows[1][1] ~= "key" or rows[2][2] ~= name or rows[3][2] ~= role then
    error("unexpected table: " .. tostring(rows[2][2]) .. "/" .. tostring(rows[3][2]))
  end
end)

register([[^I load (\d+) rows for "([^"]+)":$]], function(count, who, rows)
  state.loaded = { count = tonumber(count), who = who, rows = rows }
end, { table = true })

register([[^the loaded table has (\d+) rows starting "([^"]+)" for "([^"]+)"$]], function(count, first, who)
  local loaded = state.loaded
  if loaded == nil then
    error("nothing loaded")
  end
  if #loaded.rows ~= tonumber(count) then
    error("loaded rows = " .. tostring(#loaded.rows) .. ", want " .. count)
  end
  if loaded.rows[1][1] ~= first then
    error("first cell = " .. tostring(loaded.rows[1][1]) .. ", want " .. first)
  end
  if loaded.who ~= who then
    error("who = " .. tostring(loaded.who) .. ", want " .. who)
  end
end)

register([[^I prepare the widgets page for "([^"]+)"$]], function(name)
  local widgets = require("pages.widgets")
  state.greeting = widgets.new(name).greeting
end)

register([[^the widgets page greets "([^"]+)"$]], function(want)
  if state.greeting ~= want then
    error("greeting = " .. tostring(state.greeting) .. ", want " .. want)
  end
end)

register([[^scenario state is empty$]], function()
  if state.scenario_value ~= nil then
    error("scenario state leaked: " .. tostring(state.scenario_value))
  end
end)

register([[^I store "([^"]+)" in scenario state$]], function(value)
  state.scenario_value = value
end)

register([[^scenario state value is "([^"]+)"$]], function(want)
  if state.scenario_value ~= want then
    error("scenario value = " .. tostring(state.scenario_value) .. ", want " .. want)
  end
end)

register([[^I print "([^"]+)"$]], function(message)
  print(message)
end)

register([[^I log "([^"]+)"$]], function(message)
  local log = require("log")
  local ok, err = log.info(message)
  if err ~= nil then
    error(err)
  end
end)

register([[^the expected suite is "([^"]+)"$]], function(name)
  state.expected = name
end)

register([[^the counter page starts at zero$]], function()
  local counter = require("pages.counter")
  counter.count = counter.count + 1
  if counter.count ~= 1 then
    error("counter page state leaked across suites: " .. tostring(counter.count))
  end
end)
