-- A handler can override status; otherwise this script's default is used.
status = "active"

local labels = { active = "Active", paused = "Paused", retired = "Retired" }

function status_label(value)
  return labels[value] or "Unknown"
end

function status_class(value)
  return "status-pill status-" .. (value or "unknown")
end
