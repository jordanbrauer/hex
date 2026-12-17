Translate text from the application's gettext catalogues.

The module wraps the application's multi-locale translator — the same object
hex/i18n/provider builds from the configured gettext tree. `i18n.use`
switches the active language; every translate function resolves against it.
A missing msgid is returned unchanged — the fallback language is not a
second lookup.

Messages use Go's `fmt` verbs (`%s`, `%d`, …), so formatting arguments are
positional. Lua cannot spread a list into a Go variadic call, so they travel
as an optional trailing array table whose elements are spread in order:

```lua
local s, err = i18n.t("Hello, %s", {"world"})
local s, err = i18n.tn("%d apple", "%d apples", 3, {3})
```

Omit the table for messages without verbs. The plural count `n` is separate
from `vars`: when the message renders it with `%d`, pass it in `vars` too.

`t` uses the primary domain; the `d` variants (`td`, `tdn`) name a different
domain explicitly. The `c` variants (`tc`, `tnc`) disambiguate a msgid with
a context, for words that translate differently by meaning.

Every function returns the `(value, err)` tuple: the result and `nil` on
success, `nil` and a structured error table on failure. A missing translation is not an
error — gettext returns the msgid unchanged — so `i18n.is_translated` is how
a script tells a real translation from a passthrough.

`i18n.use` is the only function that mutates the translator: after it
succeeds, every later translate call in the same application uses that
language.
