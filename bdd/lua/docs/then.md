Register a Then step expression and its Lua/Teal handler.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). Capture groups arrive at `fn` as strings in
expression order; declare a trailing doc-string `string` or data-table
`{ {string} }` parameter with `{ docstring = true }` / `{ table = true }`.
Raise `error(message)` to fail the step with a line-numbered Lua traceback.

`then` is a Lua and Teal reserved word, so call it with bracket syntax
(`bdd["then"](...)`); `step` is the keyword-neutral alias when a dot call
reads better.

```lua
local bdd = require("bdd")

local ok, err = bdd["then"]("^the greeting is \"([^\"]+)\"$", function(want)
  if state.greeting ~= want then
    error("greeting = " .. tostring(state.greeting) .. ", want " .. want)
  end
end)
if not ok then error(err) end
```

Returns `true` and `nil` on success; `(nil, message)` when the expression is
invalid, exceeds the supported capture arity, `fn` is not a function, the
options table has unknown or mistyped keys, or no suite is bound.
