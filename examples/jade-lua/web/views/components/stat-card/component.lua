-- Script values are root map defaults; route query data overrides them.
label = "Components"
value = 3
note = "Rendered from a Pug template and a Lua file in this directory."

function stat_card_value(v)
  return tostring(v)
end
