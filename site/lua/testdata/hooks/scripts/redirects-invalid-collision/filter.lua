local site = require("site")

site.filter("entry.finalized", function(page, ctx)
  if page.slug ~= "/guides/one" then
    return page
  end

  page.meta.redirect_from = { "/guides/two" }
  return page
end)
