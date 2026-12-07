-- search.delete takes an array of IDs in the module descriptor. Passing a
-- bare string must fail type-checking, which proves the script is checked
-- against the generated stub rather than accepting arbitrary arguments.
local search = require("search")

search.delete("guide")
