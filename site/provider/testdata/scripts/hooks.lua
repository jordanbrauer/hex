local site = require("site")

-- The block registry is a soft dependency of site/provider: this handler must
-- render on the first build even though site/lua/provider registered after it.
site.block("callout", function(ctx)
  return '<aside class="lua-block">' .. ctx.args .. "</aside>"
end)

site.filter("markdown.html", function(html, page)
  if page.slug ~= "/guides/getting-started" then
    return html
  end

  return html .. '<p id="lua-hook">filtered by Lua</p>'
end, 20)

site.action("serve.started", function(ctx)
  serve_started = (serve_started or 0) + 1
end)
