Translate `msgid` in the active language.

`vars` is an optional array table of positional formatting arguments for the
message's `fmt` verbs, spread into the translator in order:

```lua
local s, err = i18n.t("Hello, %s", {"world"})
```

A missing translation returns the msgid unchanged with no error; check
`i18n.is_translated` when the difference matters.
