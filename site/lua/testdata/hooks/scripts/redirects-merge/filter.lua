local site = require("site")

site.filter("entry.frontmatter", function(meta, page)
  if page.slug ~= "/guides/one" then
    return meta
  end

  meta.redirect_from = { "/first" }
  return meta
end, 5)

site.filter("entry.frontmatter", function(meta, page)
  if page.slug ~= "/guides/one" then
    return meta
  end

  -- The next filter sees the previous replacement, not the authored list.
  assert(#meta.redirect_from == 1, "chained redirect_from length: " .. tostring(#meta.redirect_from))
  assert(meta.redirect_from[1] == "/first", "chained redirect_from[1]: " .. tostring(meta.redirect_from[1]))

  meta.redirect_from = { "/first", "/second" }
  return meta
end)

site.filter("entry.finalized", function(page, ctx)
  if page.slug ~= "/guides/one" then
    return page
  end

  -- Omitting redirect_from from the returned meta keeps the threaded list.
  page.meta = { tags = page.meta.tags }
  return page
end)
