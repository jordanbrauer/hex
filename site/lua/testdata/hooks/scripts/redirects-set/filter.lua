local site = require("site")

site.filter("entry.frontmatter", function(meta, page)
  if page.slug ~= "/guides/one" then
    return meta
  end

  -- A replacement list replaces the authored one outright.
  meta.redirect_from = { "old/one", "/moved/one/" }
  return meta
end)

site.filter("entry.finalized", function(page, ctx)
  if page.slug ~= "/guides/two" then
    return page
  end

  page.meta.redirect_from = { "/moved/two" }
  return page
end)
