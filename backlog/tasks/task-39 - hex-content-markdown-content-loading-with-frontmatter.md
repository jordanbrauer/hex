---
id: TASK-39
title: 'hex/content: markdown content loading with frontmatter'
status: In Progress
assignee: []
created_date: '2026-12-04T22:43:00Z'
updated_date: '2026-12-05T00:18:00Z'
labels:
  - feature
milestone: m-2
dependencies: []
references:
  - docs/adr/0019-hex-content.md
ordinal: 39000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0019 (docs/adr/0019-hex-content.md, already landed; implementation spec: backlog/docs/zine/doc-8 - hex-content-Loader-Spec.md). New top-level package: Loader{Source fs.FS, Include func(path) bool, Slug, Mark Markdown} → Page{Path, Slug, Meta, Frontmatter []byte, HTML, PlainText, TOC, Modified}. Two-phase Scan/Render (cross-file wikilink resolvers need all frontmatter before bodies render) + Load convenience. Opinion-free: no tag/section/alias concepts. Goldmark pipeline config (GFM/footnotes/typographer/linkify/chroma/unsafe + Extenders). Unmarshal[T] helper over raw frontmatter bytes. content/provider binds *Loader as "content" + Configs() (content.toml/cue); content FS supplied by consumer. New dep: yaml.v3 (already indirect? verify). Separate from view/md by design. Follow add-hex-package skill. Sequencing step 3.
<!-- SECTION:DESCRIPTION:END -->
