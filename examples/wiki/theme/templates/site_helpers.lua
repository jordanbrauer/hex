-- Root template-script scope: functions become template funcs and top-level
-- values become map-root data defaults for every theme template.

local function trim(value)
  return (value:gsub("^%s+", ""):gsub("%s+$", ""))
end

function script_badge(label)
  return SafeHTML('<span class="inline-flex rounded-full border border-line bg-surface px-2.5 py-0.5 text-xs">' .. trim(label) .. "</span>")
end

function pugGreeting(name)
  return "pug:" .. trim(name)
end

site_edition = "template scripts demo"
