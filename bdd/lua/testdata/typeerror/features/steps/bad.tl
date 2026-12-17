-- Deliberately ill-typed: assigning a string to a number must fail suite load.
local wrong: number = "not a number"

Given("^a broken Teal step$", function()
end)

return wrong
