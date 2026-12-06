---
title: Theming
summary: Overlay a brand theme with a directory — tokens, templates, and assets.
aliases: [theme, branding]
tags: [guides, theming]
infobox:
  layer: "the project's theme (tokens + template overrides)"
  files: "theme.toml, templates/, assets/"
---

# Theming

A theme is a directory:

```text
theme/
├── theme.toml     # [theme] name, [tokens] colour/font/spacing
├── templates/     # pages + partials (override a subset)
└── assets/        # CSS/JS/images
```

Point the site at it with `--theme` (or a `theme = "../theme"` key in
`site.toml`, which this example uses); anything you do not override comes from
the base theme you compose with. This example overrides the header partial,
adds a `brand.css`, and sets accent/spacing tokens — the accent colour you see
around this site.

## Token names

Tokens use the same kebab-case names the CSS custom properties use:
`color-bg`, `color-surface`, `color-text`, `color-muted`, `color-accent`,
`color-accent-text`, `color-border`, `font-sans`, `font-mono`, `radius`,
`gap`, `max-width`. Unknown keys become `--hex-custom-<key>`.

Back to [[Getting Started]].
