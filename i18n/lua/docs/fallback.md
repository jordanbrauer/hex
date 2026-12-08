Return the fallback language code, e.g. `"en"`.

The fallback is fixed when the application builds its translator and is the
language used before any `use` call. It is not a second lookup: a msgid the
active catalogue lacks is returned unchanged.
