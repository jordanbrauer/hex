local site = require("site")

site.filter("entry.frontmatter", function(meta, page)
  if page.slug ~= "/guides/one" then
    return meta
  end

  assert(type(meta.redirect_from) == "table", "entry.frontmatter redirect_from table")
  assert(#meta.redirect_from == 2, "entry.frontmatter redirect_from length: " .. tostring(#meta.redirect_from))
  assert(meta.redirect_from[1] == "/old-one", "entry.frontmatter redirect_from[1]: " .. tostring(meta.redirect_from[1]))
  assert(meta.redirect_from[2] == "legacy/one/", "entry.frontmatter redirect_from[2]: " .. tostring(meta.redirect_from[2]))

  -- Return a fresh meta table that omits redirect_from; merge keeps the authored list.
  return {
    title = meta.title,
    summary = meta.summary,
    tags = { "preserved" },
    aliases = meta.aliases,
    owner = meta.owner,
    verified_until = meta.verified_until,
    infobox = meta.infobox,
    extra = meta.extra,
  }
end)

site.filter("entry.finalized", function(page, ctx)
  if page.slug ~= "/guides/one" then
    return page
  end

  assert(type(page.meta.redirect_from) == "table", "page.meta redirect_from table")
  assert(#page.meta.redirect_from == 2, "page.meta redirect_from length")
  assert(page.meta.redirect_from[1] == "/old-one", "page.meta redirect_from[1]")
  assert(page.meta.redirect_from[2] == "legacy/one/", "page.meta redirect_from[2]")

  -- A replacement meta that omits redirect_from leaves the incoming list alone.
  page.meta = { tags = { "finalized" } }
  return page
end)
