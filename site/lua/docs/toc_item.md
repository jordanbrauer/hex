One heading in a page's rendered outline.

`level` is the heading depth (2 for h2, 3 for h3, …), `id` is the anchor target
in the rendered HTML, and `text` is the visible heading text. The outline
derives from the markdown AST, so a `markdown.html` filter does not change it —
adjust `page.toc` itself when a filter changes structure.
