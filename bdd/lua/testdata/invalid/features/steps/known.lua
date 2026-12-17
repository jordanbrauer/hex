local bdd = require("bdd")

local function register(expr, fn, opts)
  local ok, err = bdd.step(expr, fn, opts)
  if not ok then error(err) end
end

register("^a known step$", function() end)
register("^a plain Lua step:$", function() end)
register("^a plain Lua table step:$", function() end)
register("^a doc string step without a body$", function() end, { docstring = true })
register("^a table step without rows$", function() end, { table = true })
