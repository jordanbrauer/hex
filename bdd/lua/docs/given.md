Register a Given step expression and its Lua/Teal handler.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). Capture groups arrive at `fn` as strings in
expression order; convert them with Lua's own coercion. `fn` may declare a
trailing doc-string `string` and/or data-table `{ {string} }` argument by
setting `{ docstring = true }` / `{ table = true }` in the optional `options`
table. The shim is bound with the arity gobdd requires for the expression's
captures and declared options.

```lua
local bdd = require("bdd")

local ok, err = bdd.given("^I have (\\d+) widgets$", function(count)
  state.widgets = tonumber(count)
end)
if not ok then error(err) end
```

Returns `true` and `nil` on success; `(nil, message)` when the expression is
invalid, exceeds the supported capture arity, `fn` is not a function, the
options table has unknown or mistyped keys, or no suite is bound.
