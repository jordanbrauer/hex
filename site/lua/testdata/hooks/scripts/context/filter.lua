local site = require("site")

site.filter("markdown.html", function(html, page)
  if page.slug ~= "/guides/one" then
    return html
  end

  assert(page.slug == "/guides/one", "slug")
  assert(page.title == "Guide One", "title")
  assert(page.summary == "The first guide.", "summary")
  assert(page.source_path == "guides/one.md", "source_path: " .. tostring(page.source_path))
  assert(page.section.name == "guides", "section name: " .. tostring(page.section.name))
  assert(page.section.prefix == "/guides/", "section prefix: " .. tostring(page.section.prefix))
  assert(page.section.title == "Guides", "section title: " .. tostring(page.section.title))
  assert(#page.meta.tags == 2 and page.meta.tags[1] == "alpha" and page.meta.tags[2] == "beta", "meta tags")
  assert(#page.meta.aliases == 1 and page.meta.aliases[1] == "g1", "meta aliases")
  assert(page.meta.owner == "@jorb", "meta owner")
  assert(page.meta.verified_until == "2030-01-01T00:00:00Z", "verified_until: " .. tostring(page.meta.verified_until))
  assert(type(page.meta.extra) == "table", "meta extra")
  assert(type(page.meta.infobox) == "table", "meta infobox")
  assert(page.flags.draft == false, "flags draft")
  assert(type(page.html) == "string" and #page.html > 0, "html")
  assert(page.plaintext == nil, "plaintext is not owned by markdown.html")
  assert(page.toc == nil, "toc is not owned by markdown.html")

  return html
end)

site.filter("site.entries", function(slugs, ctx)
  assert(ctx.info.title == "Hooks Test", "info title: " .. tostring(ctx.info.title))
  assert(ctx.info.description == "A test site.", "info description")
  assert(ctx.info.github_url == "https://example.com/repo", "info github_url")
  assert(#ctx.entries == 4, "entries: " .. tostring(#ctx.entries))
  assert(ctx.entries[1].slug ~= nil and ctx.entries[1].title ~= nil, "entry summary")

  return slugs
end)

site.action("page.rendered", function(page)
  -- page.rendered owns all three artifacts.
  assert(type(page.html) == "string", "page.rendered html")
  assert(type(page.plaintext) == "string", "page.rendered plaintext")
  assert(type(page.toc) == "table", "page.rendered toc")
end)
