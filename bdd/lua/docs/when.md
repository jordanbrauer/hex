Register a When step expression and its Lua/Teal handler.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). Capture groups arrive at `fn` as strings in
expression order; declare a trailing doc-string `string` or data-table
`{ {string} }` parameter with `{ docstring = true }` / `{ table = true }`.

```lua
local bdd = require("bdd")

local ok, err = bdd.when("^I submit the form:$", function(rows)
  for _, row in ipairs(rows) do
    state.form[row[1]] = row[2]
  end
end, { table = true })
if not ok then error(err) end
```

Returns `true` and `nil` on success; `(nil, message)` when the expression is
invalid, exceeds the supported capture arity, `fn` is not a function, the
options table has unknown or mistyped keys, or no suite is bound.
