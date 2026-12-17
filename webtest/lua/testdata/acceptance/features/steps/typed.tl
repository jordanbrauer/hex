-- Teal steps type-check against the installed webtest module stub.
local webtest = require("webtest")

global state: {string:any}

Given("^the Teal step signs in and checks the widgets page$", function()
  local ok, err = webtest.header("X-Token", "teal-token")
  if err ~= nil then
    error(err)
  end

  local visited, visit_err = webtest.visit("/login")
  if visited ~= true or visit_err ~= nil then
    error(tostring(visit_err))
  end

  local page = webtest.page("/widgets", "main.widgets-page")
  local p = page:visit()
  local status: integer = p:status()
  if status ~= 200 then
    error("status = " .. tostring(status))
  end

  local h1 = p:find("h1")
  h1:has_text("Widgets"):has_class("title")
  local got: string = h1:text()
  if got ~= "Widgets" then
    error("h1 text = " .. got)
  end

  local caps, cap_err = webtest.capabilities()
  if cap_err ~= nil then
    error(cap_err)
  end

  if caps["wait_for"] then
    error("HTTP tier reported wait_for capability")
  end
end)
