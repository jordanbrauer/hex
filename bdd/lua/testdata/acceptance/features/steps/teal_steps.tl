-- Teal steps for the acceptance fixture: type-check against the generated bdd stub.
local bdd = require("bdd")
local format = require("actions.format")
local tagged = require("pages.tagged")

global state: {string:any}

local ok_record, err_record = bdd.when("^the Teal step records \"([^\"]+)\"$", function(value: string)
  state.teal = value
end)
if not ok_record then
  error(err_record)
end

local ok_check, err_check = bdd["then"]("^the Teal state is \"([^\"]+)\"$", function(want: string)
  local got = tostring(state.teal)
  if got ~= want then
    error("teal state = " .. got .. ", want " .. want)
  end
end)
if not ok_check then
  error(err_check)
end

local ok_action, err_action = bdd.when("^the Teal action wraps \"([^\"]+)\" as \"([^\"]+)\"$", function(value: string, want: string)
  local got = format.wrap(value)
  if got ~= want then
    error("wrapped = " .. got .. ", want " .. want)
  end
end)
if not ok_action then
  error(err_action)
end

local ok_page, err_page = bdd.when("^the tagged Teal page labels \"([^\"]+)\" as \"([^\"]+)\"$", function(name: string, want: string)
  local got = tagged.label(name)
  if got ~= want then
    error("labeled = " .. got .. ", want " .. want)
  end
end)
if not ok_page then
  error(err_page)
end
