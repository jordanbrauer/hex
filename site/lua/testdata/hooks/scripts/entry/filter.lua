local site = require("site")

site.filter("entry.frontmatter", function(meta, page)
  meta.tags = { "rewritten" }
  meta.extra = { draft = false }
  return meta
end)

site.filter("entry.finalized", function(page, ctx)
  page.title = page.title .. " (final)"
  return page
end)

site.filter("page.toc", function(items, page)
  for _, item in ipairs(items) do
    item.text = "F:" .. item.text
  end

  return items
end)

site.filter("page.plaintext", function(text, page)
  return text .. " plaintext-tail"
end)

site.filter("markdown.source", function(source, page)
  return (source:gsub("Body", "Body-filtered"))
end)

site.filter("search.document", function(doc, ctx)
  doc.fields.summary = "lua-doc-summary"
  return doc
end)
