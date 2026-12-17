Author Gherkin steps in Lua or Teal instead of Go.

`require("bdd")` is the step-authoring surface for a
`hex/bdd/lua` suite. A step file lives under `features/steps/`
(or a nested suite's `steps/` directory) and registers expressions with
`given`, `when`, `then`, or `step`. The four functions are aliases: gobdd
matches the expression against the step text without the Gherkin keyword, so
the choice is documentation for the reader, not a filter. Because `then` is a
Lua and Teal reserved word, call it as `bdd["then"](...)` (or use `bdd.step`).

```lua
local bdd = require("bdd")

bdd.given("^I start with (\\d+) items$", function(count)
  state.count = tonumber(count)
end)

bdd.when("^I add (\\d+) items$", function(delta)
  state.count = (state.count or 0) + tonumber(delta)
end)

bdd["then"]("^the item count is (\\d+)$", function(want)
  assert(state.count == tonumber(want), "wrong count: " .. tostring(state.count))
end)
```

Captures arrive as strings in expression order; Lua owns coercion
(`tonumber`, `tostring`, and so on). A step that uses a doc string or data
table declares it at registration with the options table:

```lua
bdd.when("^I submit:$", function(body)
  -- body is the doc string
end, { docstring = true })

bdd.when("^I fill the form:$", function(rows)
  -- rows is an array of rows, each an array of cell strings
end, { table = true })
```

The shim arity is derived from the expression's capture groups. A definition
that takes a doc string or data table without declaring it fails pre-flight
validation with a message naming the missing option, and an undeclared
parameter does not reach gobdd's opaque arity mismatch.

Per-scenario state lives in the global `state` table, which the suite clears
before every scenario. Do not keep scenario state in upvalues or module
globals: the suite env persists across scenarios, so only `state` is
guaranteed fresh. `print` and `log` output from a step is captured into the
step's test log.

Every function returns the `(value, err)` tuple (ADR-0026): `true` and `nil`
on success, `nil` and a message when the expression does not compile, the
function is missing, the options table is invalid, or the module is not bound
to a suite.
