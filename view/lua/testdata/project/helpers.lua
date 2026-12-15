-- Root scope helper script. The filename is arbitrary; top-level globals are
-- the export surface and local definitions stay private.
local secret = "hidden"
local function private(name)
  return name .. "!"
end

function greet(name)
  return "Hello, " .. private(name) .. " (" .. brand .. ")"
end

function safe()
  return string.upper("ok")
end

brand = "Acme"
version = 2
