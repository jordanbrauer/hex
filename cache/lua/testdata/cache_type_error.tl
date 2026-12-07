-- cache.set's value is a string in the module descriptor. Passing a number
-- must fail type-checking, which proves the script is checked against the
-- generated stub rather than accepting arbitrary arguments.
local cache = require("cache")

cache.set("greeting", 42)
