Register a build-pipeline filter for one hook in decision-14's catalogue.

`name` must name a **filter** hook (`entry.include`, `entry.frontmatter`,
`markdown.source`, `markdown.html`, `page.toc`, `page.plaintext`,
`entry.finalized`, `site.entries`, `search.document`). An unknown name or an
action hook is a script error: the call returns `(nil, errTable)`.

The callback receives the hook's current value and its context table, and
returns the replacement value:

```lua
local ok, err = site.filter("markdown.html", function(html, page)
  return (html:gsub("TODO", '<span class="todo">TODO</span>'))
end, 20)

local ok, err = site.filter("site.entries", function(slugs, ctx)
  table.sort(slugs)
  return slugs
end)
```

`priority` is an optional integer: lower runs earlier, equal priorities keep
registration order, and the default is 10.

Filters are **strict**. Returning the wrong value type, or raising a Lua error
(`error("boom")`), fails the build — output is never silently half-filtered. A
callback may also return `value, errTable` (or a raw message string, which maps
to a structured error table) to report a failure without throwing.

Value shapes per hook:

| Hook | Value |
|---|---|
| `entry.include` | boolean — return `false` to drop the page |
| `entry.frontmatter` | `frontmatter` table — mutate and return it |
| `markdown.source`, `markdown.html`, `page.plaintext` | string |
| `page.toc` | array of `toc_item` tables |
| `entry.finalized` | `page` table — title, summary, meta and flags apply; the slug cannot change |
| `site.entries` | array of slug strings — reorder or omit; unknown or duplicate slugs fail the build |
| `search.document` | `document` table — fields you leave out keep their value; the id cannot change |

Record-shaped values merge onto the value you received: return the table after
changing the keys you care about, and the rest keep their incoming values.
