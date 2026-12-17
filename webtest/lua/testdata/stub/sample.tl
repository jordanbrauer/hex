-- Sample Teal script exercising the generated webtest module stub.
local webtest = require("webtest")

local page = webtest.page("/widgets", "main.widgets-page")
local visited = page:visit()
local status: integer = visited:status()
local h1 = visited:find("h1")
h1:has_text("Widgets"):has_class("title")
local text: string = h1:text()
local href: string = h1:attr("data-href")

local ok, err = webtest.visit("/widgets")
local seen, not_seen = webtest.see(text), webtest.not_see("missing")
local current: string = webtest.current_path()
local body: string = webtest.body()
local capabilities, cap_err = webtest.capabilities()
local diagnostic, dump_err = page:dump()
if diagnostic ~= nil or dump_err ~= nil then
  error(tostring(diagnostic) .. tostring(dump_err))
end

if capabilities["wait_for"] then
  error("unexpected wait_for capability")
end

if err ~= nil or cap_err ~= nil then
  error(tostring(ok) .. tostring(seen) .. tostring(not_seen) .. current .. body .. href .. tostring(status))
end
