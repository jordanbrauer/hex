The outcome of a statement run through `db.exec`.

`rows_affected` is the number of rows the statement changed, and
`last_insert_id` is the driver-assigned ID of the row an insert created.
Either field is absent when the driver does not report it.
