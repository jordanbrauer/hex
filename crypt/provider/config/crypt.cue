// Schema for hex/crypt configuration.
//
// Keys are validated when the crypt provider boots so it can report a
// canonical crypt error; the schema only constrains value types.
key?:      string
previous?: [...string]
