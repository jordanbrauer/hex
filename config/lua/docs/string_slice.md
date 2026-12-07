Read `key` as a list of strings.

The result is a Lua array table, empty when the key is missing. The Lua name
is `string_slice`; the Go API it wraps is `config.Store.StringSlice`
(ADR-0026).
