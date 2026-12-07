Report whether `msgid` has a non-empty translation in the active language's
primary domain.

It returns `false` for a msgid that only passes through untranslated, which
is how a script distinguishes a real translation from `i18n.t` returning the
msgid unchanged. It checks the singular form, so it answers the question for
non-plural messages.
