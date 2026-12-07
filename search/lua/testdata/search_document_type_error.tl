-- search.add takes an array of `document` records whose `id` is a string.
-- A numeric ID must fail type-checking, which proves the generated document
-- record carries real field types rather than `any`.
local search = require("search")

search.add({
    {id = 42, fields = {title = "Guides"}},
})
