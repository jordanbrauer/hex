The subset of a page's frontmatter visible on its context: tags, aliases,
redirects, owner, freshness and the infobox.

It is the decoded frontmatter without `title` and `summary`, which the page
record carries at the top level (decision-14). `aliases` are alternate titles
wikilinks may resolve to, and `redirect_from` lists retired route paths that
permanently redirect to this page — URLs, not wikilink names.
`verified_until` is an RFC 3339 timestamp or `""`, `infobox` is the ordered
metadata card, and `extra` holds every frontmatter key the engine does not
interpret — including `draft`, which the flags record also exposes.

On a page context the table is read-only by convention: return a replacement
from `entry.finalized` to change meta. Returning a replacement `redirect_from`
list replaces the authored one outright, `{}` clears it, and leaving the key
out preserves it. Redirect sources you set are validated like frontmatter
`redirect_from` and fail the build when invalid.
