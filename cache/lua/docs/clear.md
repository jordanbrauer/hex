Remove every entry from the cache.

Drivers that treat a full flush as destructive (shared Redis, for example)
may refuse; that refusal arrives as `(nil, errTable)`. Returns
`(true, nil)` on success.
