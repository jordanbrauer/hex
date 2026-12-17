local function explode()
  error("kaboom from lua")
end

Given("^the script fails inside a function$", function()
  explode()
end)

Given("^the bound Go function panics$", function()
  boom()
end)
