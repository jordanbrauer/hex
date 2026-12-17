-- The ambient step_options record declares table as boolean; a string must fail.
When("^a step$", function()
end, { table = "yes" })
