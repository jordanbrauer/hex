local site = require("site")

site.filter("entry.frontmatter", function(meta, page)
  if page.slug ~= "/guides/one" then
    return meta
  end

  meta.redirect_from = { "/old.html" }
  return meta
end)
