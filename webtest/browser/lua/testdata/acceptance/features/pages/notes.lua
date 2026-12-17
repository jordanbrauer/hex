-- Plain Lua page object loaded from the test-owned features tree.
local webtest = require("webtest")
local actions = require("actions.notes")

local notes = {}

function notes.new()
  local page = webtest.page("/notes", "main.notes-page")

  function page:create(title, body)
    return actions.create_note(self, title, body)
  end

  function page:cards()
    return self:component("ul.notes-list")
  end

  return page
end

return notes
