---
title: Welcome
summary: A complete documentation site in one content tree, built and previewed by the hex CLI.
tags: [overview]
---

# hex docs

This example is the canonical demonstration of the site engine: a content
tree plus a brand theme, with **no application code**. Run it with:

```sh
hex gen docs --dir examples/wiki/content --serve --dev
hex gen docs --dir examples/wiki/content --out dist/wiki-example
```

The theme and the frontend build are declared in `site.toml`, so no
`--theme`/`--assets` flags are needed.

Start with [[Getting Started]], see how [[Theming]] works, or add server-side
helpers with [[Template scripts]].

> [!NOTE]
> Everything here is content: frontmatter carries the structure, wikilinks
> carry the graph, and the theme carries the brand. There is no Go in this
> example.
