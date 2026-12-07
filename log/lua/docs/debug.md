Write a `DEBUG` record.

`attrs` is an optional table of structured key/value fields, converted with
lua/conv. The record is dropped when the configured handler level is above
`DEBUG`, but the call still succeeds.

Returns `true` and `nil` on success.
