-- This directory's scope: only templates rendered from components/notification
-- (and its descendants) see these globals.
kind = "info"
message = "Colocated Lua values supply defaults; handler map data overrides them."

local titles = { success = "Success", info = "Notice", warning = "Warning" }
local icons = { success = "✓", info = "i", warning = "!" }

function notification_title(value)
  return titles[value] or "Notice"
end

function notification_icon(value)
  return icons[value] or "•"
end
