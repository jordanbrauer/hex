Translate the plural of `singular`/`plural` for the count `n`, disambiguated
by the `ctx` message context.

It combines `i18n.tn` and `i18n.tc`: the catalogue entry carries both a
context and plural forms. `n` must be an integer, and `vars` is the optional
positional formatting array table — include the count itself when the message
renders it.
