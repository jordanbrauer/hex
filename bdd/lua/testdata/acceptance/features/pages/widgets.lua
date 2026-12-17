-- Page module resolved from features/pages/widgets.lua, composing actions.
local auth = require("actions.auth")
local guard = require("actions.admin.guard")
local widgets = {}

function widgets.new(name)
  local greeting = auth.greet(name)
  if not guard.allowed(name) then
    greeting = "Denied"
  end

  return {
    name = name,
    greeting = greeting,
  }
end

return widgets
