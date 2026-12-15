-- Root template scope: inherited by the layout, page, component, and partial.
site_name = "Jade and Lua"
greeting = "Hello, world!"
name = "friend"

function greeting_for(who)
  return "Hello, " .. (who or name) .. "!"
end
