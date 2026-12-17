Register a Then step expression and its Lua/Teal handler.

In a step file call the global `Then(expr, fn, options?)` directly — the
capitalized global avoids Lua and Teal's reserved `then` keyword. The module
function `require("bdd")["then"]` is the same registration for advanced,
programmatic use and returns the `(true, nil)` / `(nil, errTable)` tuple; the
global raises a Lua error carrying the calling script's path and line instead.

`expr` is a Go regular expression matched against the Gherkin step text (the
keyword is not part of the text). Capture groups arrive at `fn` as strings in
expression order; declare a trailing doc-string `string` or data-table
`{ {string} }` parameter with `{ docstring = true }` / `{ table = true }`.
Raise `error(message)` to fail the step with a line-numbered Lua traceback.

```lua
Then("^the greeting is \"([^\"]+)\"$", function(want)
  if state.greeting ~= want then
    error("greeting = " .. tostring(state.greeting) .. ", want " .. want)
  end
end)
```

The global returns no values on success and raises a Lua error on an invalid
expression, non-function handler, unknown/mistyped options, too many capture
groups, or an unbound suite. The module function returns `true` and `nil` on
success; `(nil, errTable)` for the same failures.
