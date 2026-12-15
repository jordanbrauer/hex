-- The pages/ scope is shared by pages and inherited by pages' descendants.
local suffix = " widgets"

function page_heading()
  return "Component gallery"
end

function item_count(items)
  return string.format("%d%s", #items, suffix)
end

page_subtitle = "Pug and Lua, without a component registry"
