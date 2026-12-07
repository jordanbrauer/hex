-- disk.put's content is a string in the module descriptor. Passing a number
-- must fail type-checking, which proves the script is checked against the
-- generated stub rather than accepting arbitrary arguments.
local disk = require("disk")

disk.put("notes/hello.txt", 42)
