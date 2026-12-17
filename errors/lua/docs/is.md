Report whether an error matches a definition or code.

`errors.is(err, definition_or_code)` compares the structured error table's
`code` with another error/definition table's `code` or with a literal code
string. It returns `(true, nil)` on a match, `(false, nil)` otherwise, and the
`(nil, err)` tuple when an argument is malformed. A nil error never matches.
