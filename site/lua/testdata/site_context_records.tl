-- Spliced into the generated stub, before its `return site`: these
-- annotations type-check the `page`, `page_meta`, `toc_item` and
-- `site_context` records against decision-14's documented context shapes.
local p: page = {
    slug = "/guides/one",
    title = "Guide One",
    summary = "The first guide.",
    source_path = "guides/one.md",
    section = { name = "guides", prefix = "/guides/", title = "Guides" },
    meta = {
        tags = { "alpha", "beta" },
        aliases = { "g1" },
        redirect_from = { "/old-guide" },
        owner = "@jorb",
        verified_until = "2030-01-01T00:00:00Z",
        infobox = { { key = "related", value = "Connection Account" } },
        extra = { draft = false },
    },
    flags = { draft = false },
    html = "<h1>Guide One</h1>",
    plaintext = "Guide One",
    toc = { { level = 2, id = "section-one", text = "Section One" } },
}

local s: site_context = {
    info = { title = "Hooks Test", description = "A test site.", github_url = "https://example.com/repo" },
    entries = { { slug = "/guides/one", title = "Guide One", summary = "The first guide." } },
}

-- Every decision-14 page field, read at its declared type.
local slug: string = p.slug
local title: string = p.title
local summary: string = p.summary
local source_path: string = p.source_path
local section_name: string = p.section.name
local section_prefix: string = p.section.prefix
local section_title: string = p.section.title
local tags: {string} = p.meta.tags
local aliases: {string} = p.meta.aliases
local redirect_from: {string} = p.meta.redirect_from
local owner: string = p.meta.owner
local verified_until: string = p.meta.verified_until
local infobox: {infobox_field} = p.meta.infobox
local extra: {string:any} = p.meta.extra
local draft: boolean = p.flags.draft

-- The artifacts are nilable: present only for the hook that owns them.
local html: string | nil = p.html
local plaintext: string | nil = p.plaintext
local toc: {toc_item} | nil = p.toc

-- The site context: info plus one summary per published page.
local info_title: string = s.info.title
local info_description: string = s.info.description
local info_github: string = s.info.github_url
local entries: {entry_summary} = s.entries
local first_slug: string = s.entries[1].slug
local first_title: string = s.entries[1].title
local first_summary: string = s.entries[1].summary

-- The entry.frontmatter record exposes the same frontmatter fields, including
-- redirect_from as a string list.
local fm: frontmatter = {
    title = "Guide One",
    summary = "The first guide.",
    aliases = { "g1" },
    redirect_from = { "/old-guide" },
    tags = { "alpha", "beta" },
    owner = "@jorb",
    verified_until = "2030-01-01T00:00:00Z",
    infobox = { { key = "related", value = "Connection Account" } },
    extra = { draft = false },
}
local fm_redirect_from: {string} = fm.redirect_from
