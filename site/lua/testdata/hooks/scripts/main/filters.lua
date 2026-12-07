local site = require("site")

-- Priorities order the chain, lowest first; equal priorities keep the
-- registration order below.
site.filter("markdown.html", function(html, page)
  return html .. "<!-- p5 -->"
end, 5)

site.filter("markdown.html", function(html, page)
  return html .. "<!-- p10 -->"
end)

site.filter("markdown.html", function(html, page)
  if page.slug ~= "/guides/one" then
    return html
  end

  return html .. '<p id="lua-filter">filtered ' .. page.title .. "</p>"
end, 20)

site.filter("markdown.html", function(html, page)
  return html .. "<!-- a30 -->"
end, 30)

site.filter("markdown.html", function(html, page)
  return html .. "<!-- b30 -->"
end, 30)
