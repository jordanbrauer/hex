-- Spliced into the generated stub: `page.meta.tags` is an array of strings, so
-- reading it as a plain string must be a Teal type error. This pins the
-- record's field type: if the generated stub ever declared tags as a string,
-- the read would compile and this test would fail.
local function read_tags(p: page)
    local tags: string = p.meta.tags
end
