Switch the active language to `lang`.

Returns `(true, nil)` on success and `(nil, errTable)` when `lang` was not
loaded by the application's translator. Switching affects every later
translate call in the application, so it is application-wide state rather
than script state.
