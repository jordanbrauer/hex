local seen = {}

Given('^the global Given alias records "([^"]+)"$', function(value)
  seen[#seen + 1] = value
end)

When('^the global When alias records "([^"]+)"$', function(value)
  seen[#seen + 1] = value
end)

Then('^the global Then alias records "([^"]+)"$', function(value)
  seen[#seen + 1] = value
end)

Step('^the global Step alias records "([^"]+)"$', function(value)
  seen[#seen + 1] = value
end)

Then('^the global alias log is "([^"]+)"$', function(want)
  local got = table.concat(seen, ",")
  if got ~= want then
    error("alias log = " .. got .. ", want " .. want)
  end
end)

Given("^global scenario state is empty$", function()
  if state.value ~= nil then
    error("global scenario state leaked: " .. tostring(state.value))
  end
  if state.rows ~= nil or state.doc ~= nil then
    error("global scenario state leaked rows/doc")
  end
end)

When('^the global step records (\\d+) rows for "([^"]+)":$', function(count, who, rows)
  state.count = tonumber(count)
  state.who = who
  state.rows = rows
end, { table = true })

Then('^the global step recorded (\\d+) rows starting "([^"]+)" for "([^"]+)"$', function(count, first, who)
  if state.count ~= tonumber(count) then
    error("count = " .. tostring(state.count) .. ", want " .. count)
  end
  if state.who ~= who then
    error("who = " .. tostring(state.who) .. ", want " .. who)
  end
  if state.rows == nil or #state.rows ~= tonumber(count) then
    error("rows = " .. tostring(state.rows and #state.rows) .. ", want " .. count)
  end
  if state.rows[1][1] ~= first then
    error("first = " .. tostring(state.rows[1][1]) .. ", want " .. first)
  end
end)

When("^the global step reads:$", function(doc)
  state.doc = doc
end, { docstring = true })

Then('^the global doc is "([^"]+)"$', function(want)
  if state.doc ~= want then
    error("doc = " .. tostring(state.doc) .. ", want " .. want)
  end
end)

When('^the global scenario stores "([^"]+)"$', function(value)
  state.value = value
end)

Then('^the global scenario value is "([^"]+)"$', function(want)
  if state.value ~= want then
    error("value = " .. tostring(state.value) .. ", want " .. want)
  end
end)

local bdd = require("bdd")

local ok, err = bdd.step("^the module alias registers via require$", function()
  state.module_marker = "module"
end)
if not ok then
  error(err)
end

Then("^the global module marker is set$", function()
  if state.module_marker ~= "module" then
    error("module marker = " .. tostring(state.module_marker))
  end
end)
