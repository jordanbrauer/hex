local guard = {}

function guard.allowed(name)
  return name == "Ada"
end

return guard
