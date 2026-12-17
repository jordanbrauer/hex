-- Sample Teal script exercising browser-only webtest module methods.
local webtest = require("webtest")

local page = webtest.page("/interactions", "main.interactions-page")
local caps, caps_err = webtest.capabilities()

if caps_err ~= nil then
  error(caps_err)
end

local visited = page:visit()
visited:wait_for(".delayed-visible")
visited:find("#toggle"):click()
visited:find("#name"):fill("Ada")

local value: any = visited:evaluate("1 + 1")
local html: string = visited:html()
local element_html: string = visited:find("h1"):html()
local shot: string = visited:screenshot()
local dump: string = visited:dump()
local handled, dialog_err = visited:handle_dialog(true)

if caps["wait_for"] and dialog_err ~= nil then
  error(tostring(value) .. html .. element_html .. shot .. dump .. tostring(handled))
end
