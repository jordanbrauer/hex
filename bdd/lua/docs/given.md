Register a Given step expression and its Lua/Teal handler.

In a step file call the global `Given(expr, fn, options?)` directly. The
module function `require("bdd").given` is the same registration for advanced,
programmatic use and returns the `(true, nil)` / `(nil, errTable)` tuple; the
global raises a Lua error carrying the calling script's path and line instead.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). Capture groups arrive at `fn` as strings in
expression order; convert them with Lua's own coercion. `fn` may declare a
trailing doc-string `string` and/or data-table `{ {string} }` argument by
setting `{ docstring = true }` / `{ table = true }` in the optional `options`
table. The shim is bound with the arity gobdd requires for the expression's
captures and declared options.

```lua
Given("^I have (\\d+) widgets$", function(count)
  state.widgets = tonumber(count)
end)
```

The global returns no values on success and raises a Lua error on an invalid
expression, non-function handler, unknown/mistyped options, too many capture
groups, or an unbound suite. The module function returns `true` and `nil` on
success; `(nil, errTable)` for the same failures.
