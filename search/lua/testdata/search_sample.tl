-- Exercises the search module's Lua surface: every function in the
-- generated search/lua/search.d.tl record is called with its declared
-- argument and return types, and the auxiliary records (document, query,
-- hit, results) are used through inference — the returned results table is
-- annotated as `results` in the stub, so `total`/`hits` and the hit fields
-- must exist, and add's document tables must match the `document` record.
--
-- The auxiliary records are declared by the stub, not the calling script:
-- requiring a .d.tl exports the module's record, so scripts reach the
-- others through what the functions accept and return.
local search = require("search")

local documents = {
    {id = "guide", fields = {title = "Guides", body = "how to build"}},
    {id = "ref", fields = {title = "Reference", body = "every function"}},
}

local n: integer = search.add(documents)

local results = search.search({
    text = "guide",
    mode = "any",
    limit = 5,
    offset = 0,
    fields = {"title"},
})
local total: integer = results.total

local hits = results.hits
local first = hits[1]
local first_id: string = first.id
local first_score: number = first.score
local first_snippet: string = first.snippet

local written: integer = search.update({
    {id = "guide", fields = {title = "Guides", body = "how to build, revisited"}},
})

local removed: boolean = search.delete({"ref"})

if removed and first_id == "guide" and first_score > 0 and first_snippet ~= "" then
    return total + n + written
end

return 0
