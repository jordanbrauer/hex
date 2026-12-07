One search.

`text` is the user-facing query. `mode` is `"all"` (the default), `"any"` or
`"phrase"`. `limit` and `offset` page the results; `fields` restricts the
search to named fields. `raw` is a driver-native query string that overrides
`text` and `mode` — portable scripts never set it.
