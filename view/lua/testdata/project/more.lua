-- Shares the root scope environment with helpers.lua and can call its globals.
function shout(name)
  return string.upper(greet(name))
end

tagline = brand .. " tools"

-- Locals from helpers.lua are private to that script, not shared globals.
localPrivateLeaked = (private ~= nil) or (secret ~= nil)
