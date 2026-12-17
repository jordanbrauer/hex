-- Reusable action module resolved from features/actions/auth.lua.
local auth = {}

function auth.greet(name)
  return "Welcome, " .. name
end

return auth
