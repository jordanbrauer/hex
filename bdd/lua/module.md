Author Gherkin steps in Lua or Teal instead of Go.

Every `hex/bdd/lua` suite environment installs the global step DSL:
`Given(pattern, fn, options?)`, `When(...)`, `Then(...)`, and `Step(...)`.
A step file lives under `features/steps/` (or a nested suite's `steps/`
directory) and calls those globals directly — no `require("bdd")` and no
`(true, err)` checks. The four functions are aliases: gobdd matches the
expression against the step text without the Gherkin keyword, so the choice is
documentation for the reader, not a filter. Invalid registrations raise an
immediate Lua error carrying the script path and line.

```lua
Given("^I start with (\\d+) items$", function(count)
  state.count = tonumber(count)
end)

When("^I add (\\d+) items$", function(delta)
  state.count = (state.count or 0) + tonumber(delta)
end)

Then("^the item count is (\\d+)$", function(want)
  assert(state.count == tonumber(want), "wrong count: " .. tostring(state.count))
end)
```

Captures arrive as strings in expression order; Lua owns coercion
(`tonumber`, `tostring`, and so on). A step that uses a doc string or data
table declares it at registration with the options table:

```lua
When("^I submit:$", function(body)
  -- body is the doc string
end, { docstring = true })

When("^I fill the form:$", function(rows)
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

Teal step files type-check against ambient global declarations for `Given`,
`When`, `Then`, `Step`, and the `step_options` record, so they also need no
`require("bdd")`. Declare mutable scenario state with
`global state: {string:any}`.

`require("bdd")` remains available as an advanced, programmatic authoring
module with the same four functions (`given`, `when`, `then`, `step`) under
the module-wide `(value, err)` tuple convention (ADR-0026): `true` and `nil`
on success, `nil` and a structured error table when the expression does not compile, the
function is missing, the options table is invalid, or the module is not bound
to a suite. Because `then` is a Lua and Teal reserved word, call it as
`bdd["then"](...)` or use `bdd.step`.
