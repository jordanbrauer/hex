Translate the plural of `singular`/`plural` for the count `n` in the active
language.

`n` must be an integer; a fractional Lua number is a script error rather
than a silent truncation. The gotext plural rule of the active language
decides which form is used, and the forms are `fmt`-formatted with the
optional `vars` array table. The count is not passed implicitly — include it
in `vars` when the message renders it:

```lua
local s, err = i18n.tn("%d apple", "%d apples", 3, {3})
```
