---
title: Getting Started
summary: Frontmatter, wikilinks, callouts, code blocks, and search — everything a page can do.
aliases: [Quickstart, install]
tags: [guides, setup]
owner: "@jorb"
verified_until: 2030-01-01
infobox:
  status: Stable
  serves: "docs sites, wikis, knowledge bases"
  related: "[[Theming]], [[Service Provider]]"
---

# Getting Started

A page is a markdown file with YAML frontmatter. The frontmatter's `title`,
`summary`, `tags`, `aliases`, `owner`, `verified_until`, and `infobox` are
all interpreted by the engine; anything else lands in the page's `Extra`.

## Wikilinks

Write `[[Page Title]]` or `[[Target|display text]]` and the engine resolves
it against every page's title, aliases, slug, and slug tail — across
directories. Red links (unresolved targets) render muted and are counted in
the site stats.

See [[Theming]], [[Service Provider]], and [[Template scripts]].

## Callouts

> [!TIP]
> Callouts come from blockquotes: `> [!TIP]`, `> [!NOTE]`, `> [!WARNING]`.

## Code

```go
page, err := site.Entry("/guides/getting-started")
if err != nil {
    log.Fatal(err)
}
```

## Search

The site indexes title, aliases, tags, summary, and body at build time.
`/search?q=frontmatter` works on the served site; the static build ships a
client-side search page over `/search-index.json`.
