-- The ambient Given declaration expects expr as string; passing a number must fail.
Given(42, function()
end)
