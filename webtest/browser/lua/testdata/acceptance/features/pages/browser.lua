-- Browser-only page object used by the @browser scenario.
local webtest = require("webtest")
local browser = {}

function browser.new()
  local page = webtest.page("/interactions", "main.interactions-page")

  function page:assert_browser_tier()
    local caps, err = webtest.capabilities()
    if err ~= nil then
      error(err)
    end

    for _, name in ipairs({"wait_for", "interactions", "javascript", "dialogs", "screenshot", "html"}) do
      if not caps[name] then
        error("browser capability missing: " .. name)
      end
    end

    return self
  end

  function page:run_browser_flow()
    self:visit()
    self:find("h1"):has_text("Browser Fixture")
    local waited, wait_err = self:wait_for(".delayed-visible")
    if waited ~= self or wait_err ~= nil then
      error(tostring(wait_err))
    end

    self:find(".delayed-visible"):has_text("Ready after wait")

    self:find("#toggle"):has_attribute("data-clicks"):click()
    self:find("#toggle"):has_attribute_value("data-clicks", "1")
    self:find("#panel"):has_class("open")
    self:find("#toggle"):click()
    self:find("#toggle"):has_attribute_value("data-clicks", "2")

    local value, eval_err = self:evaluate("1 + 2")
    if eval_err ~= nil then
      error(eval_err)
    end

    if value ~= 3 then
      error("evaluate = " .. tostring(value))
    end

    self:find("#name"):fill("Ada")
    self:find("#echo-name"):has_text("Ada")

    local html, html_err = self:html()
    if html_err ~= nil then
      error(html_err)
    end

    if not string.find(html, "Browser Fixture", 1, true) then
      error("page html missing fixture text")
    end

    local element_html, element_err = self:find("h1"):html()
    if element_err ~= nil then
      error(element_err)
    end

    if not string.find(element_html, "<h1>Browser Fixture</h1>", 1, true) then
      error("element html = " .. element_html)
    end

    local shot, shot_err = self:screenshot()
    if shot_err ~= nil then
      error(shot_err)
    end

    if string.sub(shot, 1, 4) ~= "\137PNG" then
      error("screenshot is not PNG")
    end

    local dump, dump_err = self:dump()
    if dump_err ~= nil then
      error(dump_err)
    end

    if not string.find(dump, "/interactions", 1, true) then
      error("dump missing path: " .. dump)
    end

    return self
  end

  return page
end

return browser
