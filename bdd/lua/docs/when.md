Register a When step expression and its Lua/Teal handler.

In a step file call the global `When(expr, fn, options?)` directly. The module
function `require("bdd").when` is the same registration for advanced,
programmatic use and returns the `(true, nil)` / `(nil, errTable)` tuple; the
global raises a Lua error carrying the calling script's path and line instead.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). Capture groups arrive at `fn` as strings in
expression order; declare a trailing doc-string `string` or data-table
`{ {string} }` parameter with `{ docstring = true }` / `{ table = true }`.

```lua
When("^I submit the form:$", function(rows)
  for _, row in ipairs(rows) do
    state.form[row[1]] = row[2]
  end
end, { table = true })
```

The global returns no values on success and raises a Lua error on an invalid
expression, non-function handler, unknown/mistyped options, too many capture
groups, or an unbound suite. The module function returns `true` and `nil` on
success; `(nil, errTable)` for the same failures.
