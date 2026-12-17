local probe = require("probe")

Given("^a module handler panics$", function()
  local value, err = probe.explode()
  assert(value == nil, "panic handler returned a value")
  assert(err ~= nil, "panic handler returned no error")
  error(err)
end)

Given("^a structured Lua error is raised$", function()
  error(raise_structured())
end)
