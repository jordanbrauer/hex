-- Plain Lua page object loaded from the test-owned features tree.
local webtest = require("webtest")
local auth = require("actions.auth")

local widgets = {}

function widgets.new()
  local page = webtest.page("/widgets", "main.widgets-page")

  function page:sign_in_and_create(token, name, description)
    auth.sign_in(self, token)
    self:visit()
    self:fill("name", name)
    self:fill("description", description)
    self:submit_form("form.widget-form")

    return self
  end

  function page:cards()
    return self:component("ul.widgets-list")
  end

  return page
end

return widgets
