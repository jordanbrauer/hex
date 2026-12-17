-- Reusable portable action module loaded from the test-owned features tree.
local actions = {}

function actions.create_note(page, title, body)
  page:visit()
  page:fill("title", title)
  page:fill("body", body)
  page:submit_form("form.note-form")

  return page
end

return actions
