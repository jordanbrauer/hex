Register a step expression without a Given/When/Then label.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). This is the keyword-neutral alias of
`given`, `when`, and `then`: all four register the same pattern and handler.
Capture groups arrive at `fn` as strings; declare a trailing doc-string
`string` or data-table `{ {string} }` parameter with `{ docstring = true }` /
`{ table = true }`.

```lua
local bdd = require("bdd")

local ok, err = bdd.step("^the fixture \"([^\"]+)\" is loaded$", function(name)
  state.fixture = require("pages." .. name)
end)
if not ok then error(err) end
```

Returns `true` and `nil` on success; `(nil, message)` when the expression is
invalid, exceeds the supported capture arity, `fn` is not a function, the
options table has unknown or mistyped keys, or no suite is bound.
