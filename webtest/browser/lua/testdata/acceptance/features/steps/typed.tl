-- Teal step type-checked against the generated webtest module stub.
local webtest = require("webtest")

global state: {string:any}

Given("^the Teal step checks the installed webtest module$", function()
  local caps, cap_err = webtest.capabilities()
  if cap_err ~= nil then
    error(cap_err)
  end

  if type(caps) ~= "table" then
    error("capabilities is not a table")
  end

  local page = webtest.page("/notes", "main.notes-page")
  local visited = page:visit()
  local status: integer = visited:status()
  if status ~= 200 then
    error("status = " .. tostring(status))
  end

  visited:find("h1"):has_text("Notes")
end)

Given("^the Teal step checks the browser binding types$", function()
  local page = webtest.page("/interactions", "main.interactions-page")
  local visited = page:visit()
  local html, html_err = visited:html()
  if html_err ~= nil then
    error(html_err)
  end

  local shot, shot_err = visited:screenshot()
  if shot_err ~= nil then
    error(shot_err)
  end

  local dump, dump_err = visited:dump()
  if dump_err ~= nil then
    error(dump_err)
  end

  if html == "" or shot == "" or dump == "" then
    error("unexpected browser values")
  end
end)
