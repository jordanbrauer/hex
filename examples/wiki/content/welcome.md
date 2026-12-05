---
title: Welcome
summary: A complete documentation site in one content tree, served or built by the hex CLI.
tags: [overview]
---

# hex site

This example is the canonical demonstration of the site engine: a content
tree plus a brand theme, with **no application code**. Run it with:

```sh
hex site serve examples/wiki/content --theme examples/wiki/theme --dev
hex site build examples/wiki/content --theme examples/wiki/theme --out dist
```

Start with [[Getting Started]] or see how [[Theming]] works.

> [!NOTE]
> Everything here is content: frontmatter carries the structure, wikilinks
> carry the graph, and the theme carries the brand. There is no Go in this
> example.
