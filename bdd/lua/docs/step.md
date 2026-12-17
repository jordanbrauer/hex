Register a step expression without a Given/When/Then label.

In a step file call the global `Step(expr, fn, options?)` directly. It is the
keyword-neutral alias of `Given`, `When`, and `Then`: all four register the
same pattern and handler. The module function `require("bdd").step` is the
same registration for advanced, programmatic use and returns the
`(true, nil)` / `(nil, errTable)` tuple; the global raises a Lua error carrying
the calling script's path and line instead.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). Capture groups arrive at `fn` as strings;
declare a trailing doc-string `string` or data-table `{ {string} }` parameter
with `{ docstring = true }` / `{ table = true }`.

```lua
Step("^the fixture \"([^\"]+)\" is loaded$", function(name)
  state.fixture = require("pages." .. name)
end)
```

The global returns no values on success and raises a Lua error on an invalid
expression, non-function handler, unknown/mistyped options, too many capture
groups, or an unbound suite. The module function returns `true` and `nil` on
success; `(nil, errTable)` for the same failures.
