One search document: the value passed to the `search.document` filter.

`id` is the page slug the document indexes, and `fields` maps schema field
names to their indexed text. Change `fields` values to reshape what `hex/search`
stores; leave a key out and it keeps its incoming value. The id cannot change —
search results map back to pages through it, so the build fails if a filter
replaces it.
